package controller

import (
	"context"
	"crypto/sha256"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalServiceStreaming(t *testing.T) {
	// Generate 100 MiB without materializing either body.
	const size = 100 << 20
	block := strings.Repeat("droidve!", 8192)
	write := func(w io.Writer) error {
		for i := 0; i < size/len(block); i++ {
			if _, e := io.WriteString(w, block); e != nil {
				return e
			}
		}
		return nil
	}
	digest := sha256.New()
	if err := write(digest); err != nil {
		t.Fatal(err)
	}
	expected := string(digest.Sum(nil))
	check := func(r io.Reader) bool {
		h := sha256.New()
		n, err := io.Copy(h, r)
		return err == nil && n == size && string(h.Sum(nil)) == expected
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "app=keep" || r.Header.Get("X-Forwarded-Proto") != "https" || r.Host != "server.example:20000" || r.URL.RawQuery != "p=1" || !check(r.Body) {
			http.Error(w, "invalid request", 400)
			return
		}
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if e := write(w); e != nil {
			t.Error(e)
		}
	}))
	defer backend.Close()
	proxy := httptest.NewServer(localServiceProxy(backend.Listener.Addr().(*net.TCPAddr).Port, "https", "8443", "gitea"))
	defer proxy.Close()
	rd, wr := io.Pipe()
	go func() { wr.CloseWithError(write(wr)) }()
	req, _ := http.NewRequest("POST", proxy.URL+"/upload?p=1", rd)
	req.Host = "server.example:20000"
	req.Header.Set("Cookie", "droidve_session=private; app=keep")
	res, e := proxy.Client().Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	if csp := res.Header.Get("Content-Security-Policy"); csp != "frame-ancestors 'self' https://127.0.0.1:8443" {
		t.Fatal(csp)
	}
	if res.StatusCode != 200 || !check(res.Body) {
		t.Fatalf("bad stream, HTTP %d", res.StatusCode)
	}
}
func TestRemoteOversizeRejected(t *testing.T) {
	m := NewPortTunnelManager(&Hub{}, "", 0, 0)
	rec := httptest.NewRecorder()
	m.newProxyHandler("n", "i", 12345, "").ServeHTTP(rec, httptest.NewRequest("PUT", "/", strings.NewReader(strings.Repeat("x", maxProxyBodyBytes+1))))
	if rec.Code != 413 {
		t.Fatal(rec.Code)
	}
}

func TestPiHoleDashboard(t *testing.T) {
	const policy = "default-src 'none'; frame-ancestors 'none'; style-src 'self'"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Frame-Options", "DENY")
	}))
	defer backend.Close()
	for _, tc := range []struct {
		path, scheme, port, app string
		allow                   bool
	}{
		{"/admin/login", "https", "18443", "pihole", true},
		{"/admin/", "https", "", "pihole", false},
		{"/api/auth", "https", "18443", "pihole", false},
		{"/admin/", "http", "18443", "pihole", false},
		{"/admin/", "https", "18443", "other", false},
	} {
		proxy := httptest.NewServer(localServiceProxy(backend.Listener.Addr().(*net.TCPAddr).Port, tc.scheme, tc.port, tc.app))
		defer proxy.Close()
		req, _ := http.NewRequest("GET", proxy.URL+tc.path, nil)
		req.Host = "untrusted.example"
		r, e := proxy.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		want := policy
		if tc.allow {
			want = strings.Replace(policy, "frame-ancestors 'none'", "frame-ancestors https://127.0.0.1:18443", 1)
		}
		if r.Header.Get("Content-Security-Policy") != want || r.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatal(tc, r.Header)
		}
	}
}

func TestGiteaFrameScope(t *testing.T) {
	r := httptest.NewRequest("GET", "https://fake.example/", nil)
	r.Header.Set("X-Forwarded-Host", "other.example")
	for _, tt := range []struct {
		ip, port, frame string
		allow           bool
	}{
		{"127.0.0.1", "18443", "SAMEORIGIN", true},
		{"::1", "8443", "sameorigin", true},
		{"0.0.0.0", "8443", "SAMEORIGIN", false},
		{"127.0.0.1", "", "SAMEORIGIN", false},
		{"127.0.0.1", "8443", "DENY", false},
	} {
		req := r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(tt.ip)}))
		h := http.Header{}
		h.Set("X-Frame-Options", tt.frame)
		h.Add("Content-Security-Policy", "default-src 'self'")
		giteaDashboard(h, req, tt.port)
		values := h.Values("Content-Security-Policy")
		if h.Get("X-Frame-Options") != tt.frame || values[0] != "default-src 'self'" || (len(values) == 2) != tt.allow {
			t.Fatal(tt, values)
		}
		if tt.allow && values[1] != "frame-ancestors 'self' https://"+net.JoinHostPort(tt.ip, tt.port) {
			t.Fatal(values)
		}
	}
}
