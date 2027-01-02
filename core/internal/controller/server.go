package controller

import (
	"context"
	"crypto/tls"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/discovery"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/store"
	"github.com/buberlo/droidve/internal/webui"
)

// Config configures the DroidVE controller server.
type Config struct {
	ListenAddr     string
	DataDir        string
	AdminPassword  string
	PlainHTTP      bool
	PublicURL      string
	DiscoveryPort  int
	ApplianceDir   string
	ProxyTLS       bool
	ProxyBind      string
	ProxyPortStart int
	ProxyPortEnd   int
	Version        string
}

// Server is the DroidVE central control plane + embedded Proxmox-style Web UI.
type Server struct {
	dashboardMu   sync.Mutex
	access        accessSession
	cfg           Config
	store         *store.Store
	hub           *Hub
	tunnels       *PortTunnelManager
	applianceDir  string
	fallbackDir   string
	imageHashes   *imageHashCache
	tlsInfo       *crypto.ClusterTLS
	caFingerprint string
	version       string
	handler       http.Handler
	httpServer    *http.Server
	discovery     *discovery.Responder
}

// New initializes the controller state store, TLS certs (when HTTPS), hub, and HTTP routes.
func New(cfg Config) (*Server, error) {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":8443"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./controller-data"
	}
	if cfg.Version == "" {
		cfg.Version = "0.1.2-mvp"
	}

	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "tmp"), 0o700); err != nil {
		return nil, fmt.Errorf("create controller tmp dir: %w", err)
	}
	if os.Getenv("TMPDIR") == "" {
		_ = os.Setenv("TMPDIR", filepath.Join(cfg.DataDir, "tmp"))
	}

	applianceDir := strings.TrimSpace(cfg.ApplianceDir)
	fallbackDir := ""
	if applianceDir == "" {
		if envDir := strings.TrimSpace(os.Getenv("DROIDVE_APPLIANCE_DIR")); envDir != "" {
			applianceDir = envDir
		} else {
			applianceDir = filepath.Join(cfg.DataDir, "appliances")
			_ = os.MkdirAll(applianceDir, 0o755)
			fallbackDir = "./appliances"
		}
	}

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	genPass, generated, err := st.EnsureAdminPassword(cfg.AdminPassword)
	if err != nil {
		return nil, fmt.Errorf("ensure admin password: %w", err)
	}
	if generated {
		log.Printf("================================================================")
		log.Printf("[controller] GENERATED ADMIN PASSWORD (printed once): %s", genPass)
		log.Printf("================================================================")
	}

	var tlsInfo *crypto.ClusterTLS
	var fp string
	if !cfg.PlainHTTP {
		tlsInfo, err = crypto.EnsureClusterTLS(cfg.DataDir)
		if err != nil {
			return nil, fmt.Errorf("init cluster TLS: %w", err)
		}
		fp = tlsInfo.CAFingerprint
	}

	bindHost := cfg.ProxyBind
	if h, _, err := net.SplitHostPort(cfg.ListenAddr); err == nil && (h == "127.0.0.1" || h == "localhost" || h == "::1") {
		bindHost = h
	}

	hub := NewHub(st)
	tunnels := NewPortTunnelManager(hub, bindHost, cfg.ProxyPortStart, cfg.ProxyPortEnd)
	if cfg.ProxyTLS {
		if tlsInfo == nil {
			return nil, fmt.Errorf("HTTPS guest ports require controller TLS")
		}
		_, tunnels.controllerPort, _ = net.SplitHostPort(cfg.ListenAddr)
		tunnels.tlsConfig = tlsInfo.ServerConfig()
	}
	hub.SetCallbacks(
		func(nodeID string, hb protocol.HostMetrics) {
			tunnels.SyncNode(nodeID, hb.Instances)
		},
		func(nodeID string) {
			tunnels.RemoveNode(nodeID)
		},
	)

	s := &Server{
		cfg:           cfg,
		store:         st,
		hub:           hub,
		tunnels:       tunnels,
		applianceDir:  applianceDir,
		fallbackDir:   fallbackDir,
		imageHashes:   newImageHashCache(),
		tlsInfo:       tlsInfo,
		caFingerprint: fp,
		version:       cfg.Version,
	}
	s.handler = s.buildRouter()
	return s, nil
}

// Handler returns the root http.Handler (useful for httptest in unit/integration tests).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// Store returns the underlying controller store.
func (s *Server) Store() *store.Store {
	return s.store
}

// Hub returns the agent WebSocket hub.
func (s *Server) Hub() *Hub {
	return s.hub
}

// Tunnels returns the dedicated per-guest PortTunnelManager.
func (s *Server) Tunnels() *PortTunnelManager {
	return s.tunnels
}

// ApplianceDir returns the primary appliance image & manifest directory.
func (s *Server) ApplianceDir() string {
	return s.applianceDir
}

func (s *Server) applianceDirs() []string {
	dirs := []string{}
	if s.applianceDir != "" {
		dirs = append(dirs, s.applianceDir)
	}
	if s.fallbackDir != "" && s.fallbackDir != s.applianceDir {
		absPrimary, err1 := filepath.Abs(s.applianceDir)
		absFallback, err2 := filepath.Abs(s.fallbackDir)
		if err1 != nil || err2 != nil || absPrimary != absFallback {
			if info, err := os.Stat(s.fallbackDir); err == nil && info.IsDir() {
				dirs = append(dirs, s.fallbackDir)
			}
		}
	}
	return dirs
}

// Fingerprint returns the Cluster CA SHA-256 hex fingerprint (empty in --http mode).
func (s *Server) Fingerprint() string {
	return s.caFingerprint
}

func (s *Server) appliances() []protocol.ApplianceManifest {
	// Load fallback first so primary applianceDir overrides fallback YAML manifests if both exist.
	dirs := s.applianceDirs()
	if len(dirs) > 1 {
		ordered := make([]string, len(dirs))
		for i := range dirs {
			ordered[i] = dirs[len(dirs)-1-i]
		}
		return protocol.LoadAppliances(ordered...)
	}
	return protocol.LoadAppliances(dirs...)
}

func (s *Server) controllerHostForRequest(r *http.Request) string {
	if r != nil && r.Host != "" {
		if h, _, err := net.SplitHostPort(r.Host); err == nil && h != "" {
			return h
		}
		if !strings.Contains(r.Host, ":") {
			return r.Host
		}
	}
	if pub := s.PublicURL(r); pub != "" {
		if u, err := url.Parse(pub); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return crypto.PreferredLANIP()
}

func (s *Server) decorateInstance(r *http.Request, nodeID string, inst *protocol.InstanceInfo) {
	if inst == nil || s.tunnels == nil {
		return
	}
	host := s.controllerHostForRequest(r)
	inst.ServiceURLs = s.tunnels.ServiceURLs(host, nodeID, *inst)
}

func (s *Server) decorateNodes(r *http.Request, nodes []*protocol.NodeRecord) {
	if s.tunnels == nil {
		return
	}
	host := s.controllerHostForRequest(r)
	for _, n := range nodes {
		for i := range n.Instances {
			n.Instances[i].ServiceURLs = s.tunnels.ServiceURLs(host, n.ID, n.Instances[i])
		}
	}
}

func (s *Server) findAppliance(name string) (protocol.ApplianceManifest, bool) {
	for _, a := range s.appliances() {
		if a.Metadata.Name == name {
			return a, true
		}
	}
	return protocol.ApplianceManifest{}, false
}

// PublicURL returns the externally reachable controller URL used for QR codes and LAN discovery.
func (s *Server) PublicURL(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		return strings.TrimRight(s.cfg.PublicURL, "/")
	}
	scheme := "https"
	if s.cfg.PlainHTTP {
		scheme = "http"
	}
	if r != nil && r.Host != "" && !strings.HasPrefix(r.Host, "127.0.0.1") && !strings.HasPrefix(r.Host, "localhost") {
		return fmt.Sprintf("%s://%s", scheme, r.Host)
	}
	host, port, err := net.SplitHostPort(s.cfg.ListenAddr)
	if err != nil {
		port = "8443"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = crypto.PreferredLANIP()
	}
	return fmt.Sprintf("%s://%s:%s", scheme, host, port)
}

func (s *Server) buildRouter() http.Handler {
	mux := http.NewServeMux()

	// Unauthenticated health, auth login, node join, and agent WS
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"version": s.version,
		})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/v1/cluster/join", s.handleClusterJoin)
	mux.HandleFunc("GET /api/v1/agent/ws", s.handleAgentWS)

	// Authenticated REST API routes
	auth := s.requireAuth
	mux.Handle("/api/v1/vms/", auth(newVMHost(s.cfg.DataDir)))
	mux.Handle("GET /api/v1/auth/tokens", auth(http.HandlerFunc(s.handleListTokens)))
	mux.Handle("DELETE /api/v1/auth/tokens/{id}", auth(http.HandlerFunc(s.handleRevokeToken)))
	mux.Handle("POST /api/v1/auth/tokens", auth(http.HandlerFunc(s.handleCreateToken)))
	mux.Handle("/api/v1/wireguard", auth(http.HandlerFunc(s.wireguard)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/recovery", auth(http.HandlerFunc(s.recovery)))
	mux.Handle("GET /api/v1/dashboard", auth(http.HandlerFunc(s.dashboard)))
	mux.Handle("PUT /api/v1/dashboard", auth(http.HandlerFunc(s.dashboard)))
	mux.Handle("GET /api/v1/cluster/resources", auth(http.HandlerFunc(s.handleClusterResources)))
	mux.Handle("POST /api/v1/cluster/pairing", auth(http.HandlerFunc(s.handleCreatePairing)))
	mux.Handle("GET /api/v1/nodes", auth(http.HandlerFunc(s.handleListNodes)))
	mux.Handle("POST /api/v1/nodes/{node}/approve", auth(http.HandlerFunc(s.handleApproveNode)))
	mux.Handle("DELETE /api/v1/nodes/{node}", auth(http.HandlerFunc(s.handleDeleteNode)))
	mux.Handle("GET /api/v1/appliances", auth(http.HandlerFunc(s.handleListAppliances)))
	mux.Handle("GET /api/v1/images", s.requireAuthOrAgent(http.HandlerFunc(s.handleListImages)))
	mux.Handle("GET /api/v1/images/{filename}", s.requireAuthOrAgent(http.HandlerFunc(s.handleDownloadImage)))
	mux.Handle("HEAD /api/v1/images/{filename}", s.requireAuthOrAgent(http.HandlerFunc(s.handleDownloadImage)))
	mux.Handle("GET /api/v1/tasks", auth(http.HandlerFunc(s.handleListTasks)))

	mux.Handle("GET /api/v1/nodes/{node}/containers/backends", auth(http.HandlerFunc(s.handleContainerBackends)))
	mux.Handle("GET /api/v1/nodes/{node}/containers/images", auth(http.HandlerFunc(s.handleContainerImages)))
	mux.Handle("POST /api/v1/nodes/{node}/containers/images/pull", auth(http.HandlerFunc(s.handleContainerPull)))
	mux.Handle("GET /api/v1/nodes/{node}/containers/volumes", auth(http.HandlerFunc(s.handleContainerVolumes)))
	mux.Handle("POST /api/v1/nodes/{node}/containers/volumes", auth(http.HandlerFunc(s.handleContainerVolumeCreate)))
	mux.Handle("POST /api/v1/nodes/{node}/containers/compose", auth(http.HandlerFunc(s.handleContainerCompose)))
	mux.Handle("GET /api/v1/nodes/{node}/containers", auth(http.HandlerFunc(s.handleContainerList)))
	mux.Handle("POST /api/v1/nodes/{node}/containers", auth(http.HandlerFunc(s.handleContainerRun)))
	mux.Handle("POST /api/v1/nodes/{node}/containers/{id}/start", auth(http.HandlerFunc(s.handleContainerStart)))
	mux.Handle("POST /api/v1/nodes/{node}/containers/{id}/stop", auth(http.HandlerFunc(s.handleContainerStop)))
	mux.Handle("DELETE /api/v1/nodes/{node}/containers/{id}", auth(http.HandlerFunc(s.handleContainerRemove)))
	mux.Handle("GET /api/v1/nodes/{node}/containers/{id}/logs", auth(http.HandlerFunc(s.handleContainerLogs)))

	mux.Handle("GET /api/v1/nodes/{node}/instances", auth(http.HandlerFunc(s.handleListInstances)))
	mux.Handle("POST /api/v1/nodes/{node}/instances", auth(http.HandlerFunc(s.handleCreateInstance)))
	mux.Handle("GET /api/v1/nodes/{node}/instances/{id}", auth(http.HandlerFunc(s.handleGetInstance)))
	mux.Handle("DELETE /api/v1/nodes/{node}/instances/{id}", auth(http.HandlerFunc(s.handleDeleteInstance)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/start", auth(s.handleInstanceAction("start_instance")))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/stop", auth(s.handleInstanceAction("stop_instance")))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/restart", auth(s.handleInstanceAction("restart_instance")))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/clone", auth(http.HandlerFunc(s.handleCloneInstance)))
	mux.Handle("GET /api/v1/nodes/{node}/instances/{id}/snapshots/{snap}/backup", auth(http.HandlerFunc(s.downloadBackup)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/snapshots/{snap}/backup", auth(http.HandlerFunc(s.downloadBackup)))
	mux.Handle("POST /api/v1/recovery-kit", auth(http.HandlerFunc(s.recoveryKit)))
	mux.Handle("POST /api/v1/nodes/{node}/backups", auth(http.HandlerFunc(s.importBackup)))
	mux.Handle("GET /api/v1/nodes/{node}/instances/{id}/snapshots", auth(http.HandlerFunc(s.handleListSnapshots)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/snapshots", auth(http.HandlerFunc(s.handleCreateSnapshot)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/snapshots/{snap}/restore", auth(http.HandlerFunc(s.handleRestoreSnapshot)))
	mux.Handle("GET /api/v1/nodes/{node}/instances/{id}/logs", auth(http.HandlerFunc(s.handleGetLogs)))
	mux.Handle("POST /api/v1/nodes/{node}/instances/{id}/desktop", auth(http.HandlerFunc(s.handleDesktop)))
	mux.Handle("GET /api/v1/nodes/{node}/instances/{id}/console", auth(http.HandlerFunc(s.handleConsoleWS)))

	// Reverse proxy to guest HTTP services via agent tunnel
	mux.Handle("/proxy/{node}/{id}/{port}", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path+"/", http.StatusTemporaryRedirect)
	})))
	mux.Handle("/proxy/{node}/{id}/{port}/{path...}", auth(http.HandlerFunc(s.handleProxy)))

	// Embedded Proxmox-style Web UI
	staticFS, err := fs.Sub(webui.Files, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	mux.Handle("/", fileServer)

	return mux
}

func (s *Server) authenticateRequest(r *http.Request) (string, bool) {
	user, _, ok := s.requestCredential(r)
	return user, ok
}

// Bind an upgraded connection to the exact credential that authorized it.
func (s *Server) requestCredential(r *http.Request) (string, string, bool) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		raw := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if user, ok := s.store.ValidateAPIToken(raw); ok {
			return user, "bearer:" + raw, true
		}
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		if user, ok := s.store.ValidateSession(c.Value); ok {
			return user, "cookie:" + c.Value, true
		}
	}
	if qTok := r.URL.Query().Get("token"); qTok != "" {
		if user, ok := s.store.ValidateAPIToken(qTok); ok {
			return user, "query:" + qTok, true
		}
	}
	return "", "", false
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != "GET" || r.Header.Get("Upgrade") != "") && !controllerOrigin(r) {
			writeError(w, http.StatusForbidden, "Use the dashboard origin")
			return
		}
		user, credential, ok := s.requestCredential(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			r = s.withConsoleAuth(r, user, credential)
		}
		next.ServeHTTP(w, r)
	})
}

// Run starts the HTTP(S) server, UDP discovery responder, and stale-node monitor until ctx is canceled.
func (s *Server) Run(ctx context.Context) error {
	defer func() { s.access.mu.Lock(); defer s.access.mu.Unlock(); s.access.close() }()
	// Stale node offline watcher (45s threshold per docs/konzept.md)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.store.MarkStaleNodesOffline(45 * time.Second)
			}
		}
	}()

	// UDP LAN discovery responder on port 48443
	if s.cfg.DiscoveryPort > 0 {
		s.discovery = &discovery.Responder{
			CurrentURL: func() string { return s.PublicURL(nil) },
			Port:       s.cfg.DiscoveryPort,
			Announcement: protocol.DiscoveryAnnouncement{
				ClusterName:   s.store.ClusterName(),
				ControllerURL: s.PublicURL(nil),
				Fingerprint:   s.caFingerprint,
				Version:       s.version,
			},
		}
		if err := s.discovery.Start(ctx); err != nil {
			log.Printf("[controller] warning: UDP LAN discovery disabled (%v)", err)
		} else {
			log.Printf("[controller] UDP LAN discovery listening on :%d", s.cfg.DiscoveryPort)
		}
	}

	s.httpServer = &http.Server{
		Addr:              s.cfg.ListenAddr,
		Handler:           s.handler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	if !s.cfg.PlainHTTP && s.tlsInfo != nil {
		s.httpServer.TLSConfig = s.tlsInfo.ServerConfig()
	}

	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.ListenAddr, err)
	}

	if s.tlsInfo != nil {
		watch, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				if err := s.tlsInfo.RefreshLocalIPs(); err != nil {
					log.Printf("[controller] refresh local certificate: %v", err)
				}
				select {
				case <-watch.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	go func() {
		<-ctx.Done()
		s.tunnels.CloseAll()
		s.hub.Shutdown()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(shutCtx)
	}()

	if s.cfg.PlainHTTP {
		log.Printf("[controller] DroidVE Controller listening on http://%s (public: %s)", ln.Addr().String(), s.PublicURL(nil))
		err = s.httpServer.Serve(ln)
	} else {
		log.Printf("[controller] DroidVE Controller listening on https://%s (public: %s)", ln.Addr().String(), s.PublicURL(nil))
		log.Printf("[controller] Cluster CA SHA-256 Fingerprint: %s", crypto.FormatFingerprint(s.caFingerprint))
		tlsLn := tls.NewListener(ln, s.httpServer.TLSConfig)
		err = s.httpServer.Serve(tlsLn)
	}

	if err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
