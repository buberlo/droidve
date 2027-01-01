package controller

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/store"
	"github.com/gorilla/websocket"
)

func consoleFixture(t *testing.T, handler http.Handler, ttl time.Duration) (*Server, func(string) (*websocket.Conn, int), string) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st}
	token, err := st.CreateSession("tester", ttl)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(s.requireAuth(handler))
	t.Cleanup(srv.Close)
	dial := websocket.Dialer{TLSClientConfig: srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone(), HandshakeTimeout: 3 * time.Second}
	return s, func(cookie string) (*websocket.Conn, int) {
		t.Helper()
		headers := http.Header{"Origin": {srv.URL}, "Cookie": {sessionCookieName + "=" + cookie}}
		ws, resp, e := dial.Dial("wss"+strings.TrimPrefix(srv.URL, "https")+"/console", headers)
		if resp == nil {
			t.Fatal(e)
		}
		if e != nil {
			resp.Body.Close()
		}
		return ws, resp.StatusCode
	}, token
}

func expectConsoleClose(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	start := time.Now()
	ws.SetReadDeadline(start.Add(2 * time.Second))
	_, _, err := ws.ReadMessage()
	if e, ok := err.(net.Error); err == nil || ok && e.Timeout() || time.Since(start) >= 2*time.Second {
		t.Fatalf("console still open: %v", err)
	}
	t.Logf("closed after %s", time.Since(start).Round(time.Millisecond))
}

func TestConsoleSession(t *testing.T) {
	for _, mode := range []string{"logout", "expiry"} {
		t.Run(mode, func(t *testing.T) {
			ttl := time.Minute
			if mode == "expiry" {
				ttl = time.Second
			}
			up := websocket.Upgrader{}
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := up.Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer ws.Close()
				defer watchConsole(r, ws)()
				for {
					typ, msg, err := ws.ReadMessage()
					if err != nil || ws.WriteMessage(typ, msg) != nil {
						return
					}
				}
			})
			s, dial, token := consoleFixture(t, handler, ttl)
			a, status := dial(token)
			if status != 101 {
				t.Fatal(status)
			}
			defer a.Close()
			other, err := s.store.CreateSession("tester", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			b, status := dial(other)
			if status != 101 {
				t.Fatal(status)
			}
			defer b.Close()
			if mode == "logout" {
				r := httptest.NewRequest("POST", "https://example.test/logout", nil)
				r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
				s.handleLogout(httptest.NewRecorder(), r)
			}
			expectConsoleClose(t, a)
			if _, status = dial(token); status != 401 {
				t.Fatal("old session accepted", status)
			}
			b.SetReadDeadline(time.Now().Add(time.Second))
			if err = b.WriteMessage(websocket.TextMessage, []byte("alive")); err != nil {
				t.Fatal(err)
			}
			if _, msg, e := b.ReadMessage(); e != nil || string(msg) != "alive" {
				t.Fatal(fmt.Sprint("independent session failed: ", e))
			}
		})
	}
}
