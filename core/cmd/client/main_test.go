package main

import (
	"net/netip"
	"testing"
)

func TestTargets(t *testing.T) {
	for host, want := range map[string]bool{"astra:8443": true, "AsTrA:8443": true, "astra.example:8443": false, "astra:443": false, "127.0.0.1:22": false, "192.168.3.6:443": true, "192.168.3.7:443": false, "example.com:443": false, "[::1]:443": false} {
		if _, ok := target(host, "astra", netip.MustParseAddrPort("10.210.77.1:8443"), netip.MustParsePrefix("192.168.3.6/32")); ok != want {
			t.Fatal(host)
		}
	}
}

func TestDashboardPort(t *testing.T) {
	dst := netip.MustParseAddrPort("10.210.77.1:38232")
	for _, h := range []string{"astra:8443", "astra:443", "127.0.0.1:38232", "example.com:38232"} {
		if _, ok := target(h, "astra", dst, netip.Prefix{}); ok {
			t.Fatal(h)
		}
	}
	if got, ok := target("astra:38232", "astra", dst, netip.Prefix{}); !ok || got != dst {
		t.Fatal(got)
	}
}
