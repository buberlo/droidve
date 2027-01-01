// Package relay carries complete WireGuard UDP datagrams over one authenticated
// WebSocket. Both endpoints retain their WireGuard keys and peer policies.
package relay

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Connect dials an explicitly configured self-hosted relay only.
func Connect(ctx context.Context, endpoint, token, ca string, port uint16) (*Link, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "wss" || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || len(token) < 32 {
		return nil, errors.New("use a wss relay address and a dedicated token")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca != "" {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(ca)) {
			return nil, errors.New("invalid relay CA")
		}
		tlsConfig.RootCAs = roots
	}
	d := websocket.Dialer{HandshakeTimeout: 6 * time.Second, TLSClientConfig: tlsConfig}
	ws, resp, e := d.DialContext(ctx, endpoint, http.Header{"Authorization": {"Bearer " + token}})
	if e != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, errors.New("relay handshake failed")
	}
	sock, e := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)})
	if e != nil {
		ws.Close()
		return nil, e
	}
	link := &Link{ws: ws, udp: sock}
	go link.run(true)
	return link, nil
}

type Link struct {
	ws     *websocket.Conn
	udp    *net.UDPConn
	closed atomic.Bool
}

func (l *Link) Active() bool { return l != nil && !l.closed.Load() }
func (l *Link) Close() {
	if l != nil && !l.closed.Swap(true) {
		l.ws.Close()
		l.udp.Close()
	}
}
func (l *Link) run(client bool) {
	defer l.Close()
	l.ws.SetReadLimit(2048)
	// Detect silent path loss even when no WireGuard packets are in flight.
	if client {
		refresh := func(string) error { return l.ws.SetReadDeadline(time.Now().Add(35 * time.Second)) }
		refresh("")
		l.ws.SetPongHandler(refresh)
		done := make(chan struct{})
		defer close(done)
		go func() {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					if l.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(4*time.Second)) != nil {
						l.Close()
						return
					}
				}
			}
		}()
	}
	var remote atomic.Pointer[net.UDPAddr]
	go func() {
		defer l.Close()
		buf := make([]byte, 2049)
		for {
			n, from, e := l.udp.ReadFromUDP(buf)
			if e != nil {
				return
			}
			if n < 32 || n > 2048 {
				continue
			}
			if !client {
				if first := remote.Load(); first != nil && first.AddrPort() != from.AddrPort() {
					continue
				}
				remote.Store(from)
			}
			l.ws.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if l.ws.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
				return
			}
		}
	}()
	for {
		kind, b, e := l.ws.ReadMessage()
		if e != nil {
			return
		}
		if kind != websocket.BinaryMessage || len(b) < 32 {
			continue
		}
		if client {
			_, e = l.udp.Write(b)
		} else if addr := remote.Load(); addr != nil {
			_, e = l.udp.WriteToUDP(b, addr)
		}
		if e != nil {
			return
		}
	}
}

// Handler owns one UDP socket per authenticated session. It pins the
// sending address until disconnect, so a client changing networks must rejoin.
func Handler(token, address string) http.Handler {
	var busy atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(token) < 32 || r.TLS == nil || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "access denied", 403)
			return
		}
		if !busy.CompareAndSwap(false, true) {
			http.Error(w, "active session", 409)
			return
		}
		defer busy.Store(false)
		addr, e := net.ResolveUDPAddr("udp4", address)
		if e != nil || addr.Port < 1024 {
			http.Error(w, "invalid endpoint", 400)
			return
		}
		sock, e := net.ListenUDP("udp4", addr)
		if e != nil {
			http.Error(w, "UDP unavailable", 503)
			return
		}
		defer sock.Close()
		ws, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if e != nil {
			return
		}
		(&Link{ws: ws, udp: sock}).run(false)
	})
}
func ValidEndpoint(s string) bool {
	h, p, e := net.SplitHostPort(s)
	n, err := strconv.ParseUint(p, 10, 16)
	return e == nil && h != "" && !strings.ContainsAny(h, "/ @\r\n") && err == nil && n >= 1024
}
