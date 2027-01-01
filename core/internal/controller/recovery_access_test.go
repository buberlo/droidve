package controller

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/serverbackup"
	"github.com/buberlo/droidve/internal/vault"
)

func TestRestoredControllerAccess(t *testing.T) {
	base := t.TempDir()
	t.Setenv("TMPDIR", base)
	source := filepath.Join(base, "source")
	start := func(home, password string) *Server {
		t.Helper()
		s, e := New(Config{DataDir: filepath.Join(home, "files/controller"), ListenAddr: "127.0.0.1:0", AdminPassword: password})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	original := rand.Text()
	src := start(source, original)
	browser, err := src.store.CreateSession("admin", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	_, api, err := src.store.CreateAPIToken("fixture")
	if err != nil {
		t.Fatal(err)
	}
	node, worker, err := src.store.RegisterNode(protocol.JoinRequest{NodeName: "fixture", OS: "linux", Arch: "arm64"}, true)
	if err != nil {
		t.Fatal(err)
	}
	code, ticket, _, err := src.store.CreatePairingTicket(time.Hour, false)
	if err != nil {
		t.Fatal(err)
	}
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(base, "archive")
	cfg := serverbackup.Settings{SourceConfirmed: true, Password: rand.Text(), Recipient: pub}
	if err = serverbackup.Export(source, archive, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"handover", "loss"} {
		t.Run(mode, func(t *testing.T) {
			keep := mode == "handover"
			dest := filepath.Join(base, mode)
			options := cfg
			replacement := ""
			if !keep {
				options = serverbackup.Settings{Password: secret, Kit: true}
				replacement = rand.Text()
			}
			if _, err := serverbackup.Restore(archive, dest, options, 16<<20); err != nil {
				t.Fatal(err)
			}
			s := start(dest, replacement)
			if (s.caFingerprint == src.caFingerprint) != keep {
				t.Fatal("unexpected CA identity")
			}
			if _, ok := s.store.AuthenticateNode(node.ID, worker); ok != keep {
				t.Fatal("worker access mismatch")
			}
			if _, ok, err := s.store.ConsumePairingTicket(code, ticket); err != nil || ok {
				t.Fatal("pending ticket survived", err)
			}
			srv := httptest.NewUnstartedServer(s.Handler())
			srv.TLS = s.tlsInfo.ServerConfig()
			srv.TLS.Certificates = []tls.Certificate{s.tlsInfo.ServerCert}
			srv.StartTLS()
			defer srv.Close()
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(s.tlsInfo.CACertPEM) {
				t.Fatal("missing CA")
			}
			client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
			defer client.CloseIdleConnections()
			check := func(label, pass, cookie, token string, want bool) string {
				t.Helper()
				method, path := "GET", "/api/v1/nodes"
				var data []byte
				if pass != "" {
					method, path = "POST", "/api/v1/auth/login"
					data, _ = json.Marshal(map[string]string{"password": pass})
				}
				req, e := http.NewRequest(method, srv.URL+path, bytes.NewReader(data))
				if e != nil {
					t.Fatal(e)
				}
				req.Header.Set("Content-Type", "application/json")
				if cookie != "" {
					req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
				}
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				res, e := client.Do(req)
				if e != nil {
					t.Fatal(e)
				}
				defer res.Body.Close()
				expected := http.StatusUnauthorized
				if want {
					expected = http.StatusOK
				}
				if res.StatusCode != expected {
					t.Fatalf("%s: HTTP %d expected %d", label, res.StatusCode, expected)
				}
				t.Logf("%s · HTTP %d", label, res.StatusCode)
				if pass != "" && want {
					for _, c := range res.Cookies() {
						if c.Name == sessionCookieName && c.Secure && c.HttpOnly && c.Value != "" {
							return c.Value
						}
					}
					t.Fatal("missing protected session cookie")
				}
				return ""
			}
			check("Original browser session", "", browser, "", keep)
			check("Original API token", "", "", api, keep)
			check("Original admin login", original, "", "", keep)
			if !keep {
				fresh := check("New administrator", replacement, "", "", true)
				check("New browser session", "", fresh, "", true)
			}
		})
	}
	cfg.SourceConfirmed = false
	denied := filepath.Join(base, "unapproved")
	if err = serverbackup.Export(source, denied, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	cfg.SourceConfirmed = true
	dst := filepath.Join(base, "forbidden")
	if _, err = serverbackup.Restore(denied, dst, cfg, 16<<20); err == nil {
		t.Fatal("handover without source consent")
	}
	if _, err = os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("failed handover published files")
	}
}
