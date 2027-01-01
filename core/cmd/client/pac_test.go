package main

import (
	"net/http/httptest"
	"net/netip"
	"os/exec"
	"testing"
)

func TestBrowserPolicy(t *testing.T) {
	const listener = "127.0.0.1:18843"
	policy := browserPolicy(listener, "Astra", netip.MustParsePrefix("192.168.178.0/24"))
	for _, tc := range []struct {
		host, method, path, origin string
		code                       int
	}{
		{listener, "GET", "/proxy.pac", "", 200},
		{"example.org", "GET", "/proxy.pac", "", 403},
		{listener, "POST", "/proxy.pac", "", 403},
		{listener, "GET", "/proxy.pac", "https://example.org", 403},
		{listener, "GET", "/proxy.pac?extra", "", 403},
		{listener, "GET", "http://example.org/proxy.pac", "", 403},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		policy(w, req)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
		if tc.code == 200 && (w.Header().Get("Content-Type") != "application/x-ns-proxy-autoconfig" || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("headers")
		}
	}
}

func TestBrowserRoutes(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for PAC logic")
	}
	for _, subnet := range []string{"", "192.168.178.0/24", "192.168.178.58/32", "10.9.0.0/16"} {
		prefix, _ := netip.ParsePrefix(subnet)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/proxy.pac", nil)
		req.Host = "127.0.0.1:18843"
		browserPolicy(req.Host, "Astra", prefix)(w, req)
		for _, host := range []string{"ASTRA", "astra", "192.168.178.58", "192.168.178.59", "192.168.179.1", "10.9.255.255", "example.org", "astra.example.org", "192.168.178.58.example.org", "::1", "192.168.178.999"} {
			addr, _ := netip.ParseAddr(host)
			want := "DIRECT"
			if host == "ASTRA" || host == "astra" || prefix.Contains(addr) {
				want = "PROXY " + req.Host
			}
			out, err := exec.Command(node, "-e", w.Body.String()+"\nprocess.stdout.write(FindProxyForURL('',process.argv[1]))", host).CombinedOutput()
			if err != nil || string(out) != want {
				t.Fatal(subnet, host, string(out), err)
			}
		}
	}
}
