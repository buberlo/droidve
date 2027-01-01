package controller

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

const (
	DefaultProxyPortStart = 20000
	DefaultProxyPortEnd   = 20999
)

type tunnelKey struct {
	nodeID    string
	instID    string
	guestPort int
}

type portTunnel struct {
	key       tunnelKey
	portName  string
	localPort int
	ln        net.Listener
	srv       *http.Server
}

// PortTunnelManager allocates dedicated per-guest controller TCP/HTTP listener ports
// so guest web apps (such as Gitea and llama.cpp) are served cleanly at root "/"
// without path-prefix breakage, tunneled over the agent's outbound WebSocket http_proxy RPC.
type PortTunnelManager struct {
	controllerPort string
	tlsConfig      *tls.Config
	hub            *Hub
	bindHost       string
	portStart      int
	portEnd        int

	mu        sync.RWMutex
	nextPort  int
	tunnels   map[tunnelKey]*portTunnel
	usedPorts map[int]bool
}

// NewPortTunnelManager creates a new PortTunnelManager over [portStart, portEnd].
// If both portStart and portEnd are 0, defaults to 20000..20999.
// If portStart < 0, dedicated port tunneling is disabled.
func NewPortTunnelManager(hub *Hub, bindHost string, portStart, portEnd int) *PortTunnelManager {
	if portStart == 0 && portEnd == 0 {
		portStart = DefaultProxyPortStart
		portEnd = DefaultProxyPortEnd
	}
	if portStart > 0 && portEnd < portStart {
		portEnd = portStart
	}
	return &PortTunnelManager{
		hub:       hub,
		bindHost:  bindHost,
		portStart: portStart,
		portEnd:   portEnd,
		nextPort:  portStart,
		tunnels:   make(map[tunnelKey]*portTunnel),
		usedPorts: make(map[int]bool),
	}
}

func (m *PortTunnelManager) scheme() string {
	if m.tlsConfig != nil {
		return "https"
	}
	return "http"
}

func (m *PortTunnelManager) enabled() bool {
	return m != nil && m.portStart > 0 && m.portEnd >= m.portStart
}

// SyncNode reconciles all active tunnels for a node based on its current instances.
func (m *PortTunnelManager) SyncNode(nodeID string, instances []protocol.InstanceInfo) {
	if !m.enabled() {
		return
	}

	profiles := map[string]string{}
	desired := make(map[tunnelKey]string)
	for _, inst := range instances {
		if inst.Status != protocol.StateRunning {
			continue
		}
		for _, pm := range inst.Ports {
			if (pm.Protocol != "" && pm.Protocol != "http") || pm.Guest <= 0 || pm.Guest > 65535 {
				continue
			}
			k := tunnelKey{nodeID: nodeID, instID: inst.ID, guestPort: pm.Guest}
			profiles[inst.ID] = inst.Appliance
			desired[k] = pm.Name
		}
	}

	var toClose []*portTunnel
	m.mu.Lock()
	for k, t := range m.tunnels {
		if k.nodeID != nodeID {
			continue
		}
		if name, keep := desired[k]; keep {
			t.portName = name
			delete(desired, k)
		} else {
			delete(m.tunnels, k)
			delete(m.usedPorts, t.localPort)
			toClose = append(toClose, t)
		}
	}

	for k, name := range desired {
		if err := m.openTunnelLocked(k, name, profiles[k.instID]); err != nil {
			log.Printf("[proxy-port] failed to allocate port for %s/%s:%d: %v", k.nodeID, k.instID, k.guestPort, err)
		}
	}
	m.mu.Unlock()

	for _, t := range toClose {
		closeTunnel(t)
	}
}

// SyncInstance reconciles tunnels for a single instance on a node.
func (m *PortTunnelManager) SyncInstance(nodeID string, inst protocol.InstanceInfo) {
	if !m.enabled() {
		return
	}

	profiles := map[string]string{}
	desired := make(map[tunnelKey]string)
	if inst.Status == protocol.StateRunning {
		for _, pm := range inst.Ports {
			if (pm.Protocol != "" && pm.Protocol != "http") || pm.Guest <= 0 || pm.Guest > 65535 {
				continue
			}
			k := tunnelKey{nodeID: nodeID, instID: inst.ID, guestPort: pm.Guest}
			profiles[inst.ID] = inst.Appliance
			desired[k] = pm.Name
		}
	}

	var toClose []*portTunnel
	m.mu.Lock()
	for k, t := range m.tunnels {
		if k.nodeID != nodeID || k.instID != inst.ID {
			continue
		}
		if name, keep := desired[k]; keep {
			t.portName = name
			delete(desired, k)
		} else {
			delete(m.tunnels, k)
			delete(m.usedPorts, t.localPort)
			toClose = append(toClose, t)
		}
	}

	for k, name := range desired {
		if err := m.openTunnelLocked(k, name, profiles[k.instID]); err != nil {
			log.Printf("[proxy-port] failed to allocate port for %s/%s:%d: %v", k.nodeID, k.instID, k.guestPort, err)
		}
	}
	m.mu.Unlock()

	for _, t := range toClose {
		closeTunnel(t)
	}
}

// RemoveInstance closes all dedicated proxy ports for a deleted/stopped instance.
func (m *PortTunnelManager) RemoveInstance(nodeID, instID string) {
	if !m.enabled() {
		return
	}
	var toClose []*portTunnel
	m.mu.Lock()
	for k, t := range m.tunnels {
		if k.nodeID == nodeID && k.instID == instID {
			delete(m.tunnels, k)
			delete(m.usedPorts, t.localPort)
			toClose = append(toClose, t)
		}
	}
	m.mu.Unlock()
	for _, t := range toClose {
		closeTunnel(t)
	}
}

// RemoveNode closes all dedicated proxy ports for a node (e.g. on disconnect or deletion).
func (m *PortTunnelManager) RemoveNode(nodeID string) {
	if !m.enabled() {
		return
	}
	var toClose []*portTunnel
	m.mu.Lock()
	for k, t := range m.tunnels {
		if k.nodeID == nodeID {
			delete(m.tunnels, k)
			delete(m.usedPorts, t.localPort)
			toClose = append(toClose, t)
		}
	}
	m.mu.Unlock()
	for _, t := range toClose {
		closeTunnel(t)
	}
}

// CloseAll shuts down every active dedicated proxy listener.
func (m *PortTunnelManager) CloseAll() {
	if !m.enabled() {
		return
	}
	var toClose []*portTunnel
	m.mu.Lock()
	for k, t := range m.tunnels {
		delete(m.tunnels, k)
		delete(m.usedPorts, t.localPort)
		toClose = append(toClose, t)
	}
	m.mu.Unlock()
	for _, t := range toClose {
		closeTunnel(t)
	}
}

// ServiceURLs returns the map of dedicated root-path URLs for a running instance.
func (m *PortTunnelManager) ServiceURLs(controllerHost, nodeID string, inst protocol.InstanceInfo) map[string]string {
	if !m.enabled() || inst.Status != protocol.StateRunning || len(inst.Ports) == 0 {
		return nil
	}
	if controllerHost == "" {
		controllerHost = "127.0.0.1"
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	urls := make(map[string]string)
	for _, pm := range inst.Ports {
		if pm.Protocol != "" && pm.Protocol != "http" {
			continue
		}
		k := tunnelKey{nodeID: nodeID, instID: inst.ID, guestPort: pm.Guest}
		t, ok := m.tunnels[k]
		if !ok {
			continue
		}
		key := strings.TrimSpace(pm.Name)
		if key == "" {
			key = "http"
		}
		if _, exists := urls[key]; exists {
			key = fmt.Sprintf("%s-%d", key, pm.Guest)
		}
		hostPort := net.JoinHostPort(controllerHost, strconv.Itoa(t.localPort))
		urls[key] = m.scheme() + "://" + hostPort + "/"
	}
	if len(urls) == 0 {
		return nil
	}
	return urls
}

func (m *PortTunnelManager) openTunnelLocked(k tunnelKey, portName, appliance string) error {
	span := m.portEnd - m.portStart + 1
	if span <= 0 {
		return fmt.Errorf("invalid proxy port range %d-%d", m.portStart, m.portEnd)
	}

	var (
		ln        net.Listener
		allocPort int
		lastErr   error
	)

	startCandidate := m.nextPort
	if m.tlsConfig != nil {
		startCandidate = m.portStart
	}
	if startCandidate < m.portStart || startCandidate > m.portEnd {
		startCandidate = m.portStart
	}

	for i := 0; i < span; i++ {
		p := m.portStart + ((startCandidate - m.portStart + i) % span)
		if m.usedPorts[p] {
			continue
		}
		addr := fmt.Sprintf("%s:%d", m.bindHost, p)
		l, err := net.Listen("tcp", addr)
		if err != nil {
			lastErr = err
			continue
		}
		ln = l
		allocPort = p
		m.nextPort = m.portStart + ((p - m.portStart + 1) % span)
		break
	}
	if ln == nil {
		if lastErr != nil {
			return fmt.Errorf("no free port in %d-%d: %w", m.portStart, m.portEnd, lastErr)
		}
		return fmt.Errorf("no free port in %d-%d", m.portStart, m.portEnd)
	}

	srv := &http.Server{
		Handler:           m.newProxyHandler(k.nodeID, k.instID, k.guestPort, appliance),
		ReadHeaderTimeout: 15 * time.Second,
	}

	t := &portTunnel{
		key:       k,
		portName:  portName,
		localPort: allocPort,
		ln:        ln,
		srv:       srv,
	}
	m.tunnels[k] = t
	m.usedPorts[allocPort] = true

	log.Printf("[proxy-port] listening on :%d -> %s/%s (127.0.0.1:%d)", allocPort, k.nodeID, k.instID, k.guestPort)
	go func() {
		if m.tlsConfig != nil {
			ln = tls.NewListener(ln, m.tlsConfig)
		}
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[proxy-port] listener :%d stopped: %v", allocPort, err)
		}
	}()

	return nil
}

func closeTunnel(t *portTunnel) {
	if t == nil {
		return
	}
	log.Printf("[proxy-port] closing :%d for %s/%s:%d", t.localPort, t.key.nodeID, t.key.instID, t.key.guestPort)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = t.srv.Shutdown(ctx)
	_ = t.ln.Close()
}

func (m *PortTunnelManager) newProxyHandler(nodeID, instID string, guestPort int, appliance string) http.Handler {
	dashboardPort := ""
	if (appliance == "gitea" || appliance == "pihole") && m.scheme() == "https" {
		dashboardPort = m.controllerPort
	}
	localProxy := localServiceProxy(guestPort, m.scheme(), dashboardPort, appliance)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if protocol.ServicePackages[appliance].Registry != "" || appliance == "navidrome" || appliance == "adguardhome" {
			// First-time setup grants administrator access. Require an authenticated
			// controller session even before an initial account exists.
			c, err := r.Cookie(sessionCookieName)
			if err != nil {
				http.Error(w, "Sign in to DroidVE first", http.StatusUnauthorized)
				return
			}
			if _, ok := m.hub.store.ValidateSession(c.Value); !ok {
				http.Error(w, "Sign in to DroidVE first", http.StatusUnauthorized)
				return
			}
		}
		if appliance == "pihole" && r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, "/admin/", http.StatusFound)
			return
		}
		if m.hub.localWorker(nodeID) {
			localProxy.ServeHTTP(w, r)
			return
		}
		var body []byte
		var err error
		if r.Body != nil {
			body, err = io.ReadAll(io.LimitReader(r.Body, maxProxyBodyBytes+1))
			if len(body) > maxProxyBodyBytes {
				http.Error(w, "request exceeds 32 MiB RPC limit", http.StatusRequestEntityTooLarge)
				return
			}
			if err != nil {
				http.Error(w, "failed reading request body", http.StatusBadRequest)
				return
			}
		}

		fwdHeaders := make(map[string][]string, len(r.Header)+2)
		for k, vals := range r.Header {
			switch strings.ToLower(k) {
			case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade":
				continue
			case "cookie":
				cleaned := stripCookieName(vals, sessionCookieName)
				if len(cleaned) > 0 {
					fwdHeaders[k] = cleaned
				}
			default:
				fwdHeaders[k] = append([]string(nil), vals...)
			}
		}
		if r.Host != "" {
			fwdHeaders["X-Forwarded-Host"] = []string{r.Host}
			fwdHeaders["X-Forwarded-Proto"] = []string{m.scheme()}
		}

		reqPath := r.URL.Path
		if reqPath == "" {
			reqPath = "/"
		}

		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()

		var proxyRes protocol.HTTPProxyResponse
		err = m.hub.Call(ctx, nodeID, "http_proxy", protocol.HTTPProxyRequest{
			InstanceID: instID,
			Port:       guestPort,
			Method:     r.Method,
			Path:       reqPath,
			RawQuery:   r.URL.RawQuery,
			Headers:    fwdHeaders,
			Body:       body,
		}, &proxyRes)
		if err != nil {
			writeRPCError(w, err)
			return
		}

		guestOriginLoopback := fmt.Sprintf("http://127.0.0.1:%d", guestPort)
		guestOriginLocalhost := fmt.Sprintf("http://localhost:%d", guestPort)
		for k, vals := range proxyRes.Headers {
			lk := strings.ToLower(k)
			if lk == "transfer-encoding" || lk == "connection" || lk == "content-length" {
				continue
			}
			for _, v := range vals {
				if lk == "set-cookie" && !guestCookie(v) {
					continue
				}
				if lk == "location" && r.Host != "" {
					if strings.HasPrefix(v, guestOriginLoopback) {
						v = m.scheme() + "://" + r.Host + strings.TrimPrefix(v, guestOriginLoopback)
					} else if strings.HasPrefix(v, guestOriginLocalhost) {
						v = m.scheme() + "://" + r.Host + strings.TrimPrefix(v, guestOriginLocalhost)
					}
				}
				w.Header().Add(k, v)
			}
		}

		if appliance == "pihole" {
			piHoleDashboard(w.Header(), r, dashboardPort)
		}
		if appliance == "gitea" {
			giteaDashboard(w.Header(), r, dashboardPort)
		}
		if proxyRes.StatusCode == 0 {
			proxyRes.StatusCode = http.StatusOK
		}
		w.WriteHeader(proxyRes.StatusCode)
		_, _ = w.Write(proxyRes.Body)
	})
}

func stripCookieName(headerVals []string, dropName string) []string {
	var out []string
	for _, hv := range headerVals {
		parts := strings.Split(hv, ";")
		var kept []string
		for _, part := range parts {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			name, _, _ := strings.Cut(p, "=")
			if strings.TrimSpace(name) == dropName {
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) > 0 {
			out = append(out, strings.Join(kept, "; "))
		}
	}
	return out
}

// Only the dedicated listener for a running service can take this path.
// Determine locality from the authenticated agent socket, never a request header.
func (h *Hub) localWorker(id string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	a := h.agents[id]
	if a == nil || a.conn == nil {
		return false
	}
	peer, ok := a.conn.RemoteAddr().(*net.TCPAddr)
	return ok && peer.IP.IsLoopback()
}

// Stream both directions directly on a combined controller/worker. Keep the
// service's browser authority, but pin the transport destination to loopback.
func localServiceProxy(port int, scheme, dashboardPort, appliance string) http.Handler {
	target := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	return &httputil.ReverseProxy{
		Transport: serviceTransport,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme = "http"
			p.Out.URL.Host = target
			p.Out.URL.User = nil
			p.Out.Host = p.In.Host
			if appliance == "gitea" {
				p.Out.Header.Set("Accept-Language", "en")
			}
			if appliance == "syncthing" {
				p.Out.Host = target
			}
			p.Out.Header.Set("X-Forwarded-Host", p.In.Host)
			p.Out.Header.Set("X-Forwarded-Proto", scheme)
			p.Out.Header.Del("X-Forwarded-Port")
			cookies := stripCookieName(p.Out.Header.Values("Cookie"), sessionCookieName)
			p.Out.Header.Del("Cookie")
			for _, v := range cookies {
				p.Out.Header.Add("Cookie", v)
			}
		},
		ModifyResponse: func(r *http.Response) error {
			cookies := r.Header.Values("Set-Cookie")
			r.Header.Del("Set-Cookie")
			for _, cookie := range cookies {
				if guestCookie(cookie) {
					r.Header.Add("Set-Cookie", cookie)
				}
			}
			if appliance == "pihole" && scheme == "https" {
				piHoleDashboard(r.Header, r.Request, dashboardPort)
			}
			if appliance == "gitea" && scheme == "https" {
				giteaDashboard(r.Header, r.Request, dashboardPort)
			}
			if loc, e := r.Location(); e == nil && loc.Scheme == "http" && (loc.Host == target || loc.Host == "localhost:"+strconv.Itoa(port)) && strings.HasPrefix(r.Header.Get("Location"), "http://") {
				loc.Host = r.Request.Host
				loc.Scheme = scheme
				r.Header.Set("Location", loc.String())
			}
			return nil
		},
	}
}

var serviceTransport = &http.Transport{ResponseHeaderTimeout: 2 * time.Minute, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 32}

// Use the browser-facing socket for both local and relayed Gitea responses.
// Keep legacy frame protection and intersect with any stricter existing CSP.
func giteaDashboard(h http.Header, r *http.Request, port string) {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || addr == nil || addr.IP == nil || addr.IP.IsUnspecified() || port == "" {
		return
	}
	frames := h.Values("X-Frame-Options")
	if len(frames) == 1 && strings.EqualFold(frames[0], "SAMEORIGIN") {
		h.Add("Content-Security-Policy", "frame-ancestors 'self' https://"+net.JoinHostPort(addr.IP.String(), port))
	}
}

// Only the authenticated, dedicated HTTPS port can host Pi-hole in DroidVE.
// Derive the parent from the listening socket, never from client headers.
// Retain DENY for old browsers and leave all other CSP directives intact.
func piHoleDashboard(h http.Header, r *http.Request, port string) {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || addr == nil || addr.IP == nil || addr.IP.IsUnspecified() || port == "" || !strings.HasPrefix(r.URL.Path, "/admin/") {
		return
	}
	policies := h.Values("Content-Security-Policy")
	if len(policies) != 1 || strings.Contains(policies[0], ",") {
		return
	}
	directives := strings.Split(policies[0], ";")
	for i, d := range directives {
		if strings.TrimSpace(d) == "frame-ancestors 'none'" {
			directives[i] = " frame-ancestors https://" + net.JoinHostPort(addr.IP.String(), port)
			h.Set("Content-Security-Policy", strings.Join(directives, ";"))
			return
		}
	}
}
