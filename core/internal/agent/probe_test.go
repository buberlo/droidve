package agent

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestCatalogueHealthReports(t *testing.T) {
	for _, tc := range []struct {
		name, app, path string
		code            int
		body            string
		ok              bool
	}{
		{"immich", "immich", "/api/server/ping", 200, `{"res":"pong"}`, true},
		{"login", "immich", "/api/server/ping", 200, "<html>Login</html>", false},
		{"redirect", "immich", "/api/server/ping", 302, "", false},
		{"oversize", "immich", "/api/server/ping", 200, `{"res":"pong"}` + strings.Repeat(" ", 65536), false},
		{"gitea", "gitea", "/api/healthz", 200, `{"status":"pass"}`, true},
		{"unhealthy", "gitea", "/api/healthz", 200, `{"status":"fail"}`, false},
		{"denied", "gitea", "/api/healthz", 403, `{"status":"pass"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("wrong endpoint or credentials")
				}
				if tc.code == 302 {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			guests := []protocol.InstanceInfo{{Appliance: tc.app, Status: protocol.StateRunning, Ports: []protocol.PortMapping{{Guest: srv.Listener.Addr().(*net.TCPAddr).Port}}}}
			probeServices(guests)
			c := guests[0].ServiceCheck
			if c == nil || c.Time.IsZero() || c.Responding != tc.ok || c.Summary == "" || guests[0].Status != protocol.StateRunning {
				t.Fatalf("invalid result %+v", c)
			}
		})
	}
}
