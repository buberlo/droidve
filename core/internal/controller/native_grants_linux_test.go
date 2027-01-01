package controller

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Real controller, TLS and same-UID socket with a synthetic panel. Physical
// keyguard changes and guest rendering require separate device exercises.
func TestPanelLease(t *testing.T) {
	t.Setenv("DROIDVE_MODULES", t.TempDir())
	for _, id := range []string{"ios", "ipados", "macos", "tvos", "watchos", "windows"} {
		t.Run(id, func(t *testing.T) {
			h := &vmHost{console: map[string]consoleLease{}}
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("id", id); h.nativeScreen(w, r) })
			s, dial, token := consoleFixture(t, handler, time.Minute)
			other, err := s.store.CreateSession("tester", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			socket := fmt.Sprintf("@dve-screen-%d-%s", os.Getuid(), id)
			for _, mode := range []string{"panel", "session"} {
				listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
				if err != nil {
					t.Fatal(err)
				}
				listener.SetDeadline(time.Now().Add(4 * time.Second))
				accepted := make(chan *net.UnixConn, 1)
				go func() {
					c, e := listener.AcceptUnix()
					listener.Close()
					if e != nil {
						accepted <- nil
						return
					}
					c.Write([]byte{1})
					accepted <- c
				}()
				client, status := dial(token)
				if status != 101 {
					listener.Close()
					t.Fatal("handshake", status)
				}
				defer client.Close()
				panel := <-accepted
				if panel == nil {
					t.Fatal("missing peer")
				}
				defer panel.Close()
				client.SetReadDeadline(time.Now().Add(2 * time.Second))
				kind, flags, err := client.ReadMessage()
				if err != nil || kind != websocket.BinaryMessage || len(flags) != 1 || flags[0] != 1 {
					t.Fatal("file grant not received", err)
				}
				h.Lock()
				done := h.console[id].done
				h.Unlock()
				if _, status = dial(other); status != 409 {
					t.Fatal("second client", status)
				}
				if mode == "panel" {
					panel.Close()
				} else if err = s.store.DeleteSession(token); err != nil {
					t.Fatal(err)
				}
				expectConsoleClose(t, client)
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("lease retained")
				}
				h.Lock()
				retained := h.sharedFiles[id] || h.console[id].done != nil
				h.Unlock()
				if retained {
					t.Fatal("grant retained")
				}
				if _, status = dial(other); status != 409 {
					t.Fatal("panel not shared", status)
				}
			}
		})
	}
}
