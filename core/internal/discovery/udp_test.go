package discovery

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestUDPDiscovery(t *testing.T) {
	// Pick a free UDP port
	tmpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("pick udp port: %v", err)
	}
	port := tmpConn.LocalAddr().(*net.UDPAddr).Port
	tmpConn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var address atomic.Value
	address.Store("https://127.0.0.1:8443")
	resp := &Responder{
		CurrentURL: func() string { return address.Load().(string) },
		Port:       port,
		Announcement: protocol.DiscoveryAnnouncement{
			ClusterName:   "Test Cluster",
			ControllerURL: "https://127.0.0.1:8443",
			Fingerprint:   "DEADBEEF",
			Version:       "0.1.0-test",
		},
	}
	if err := resp.Start(ctx); err != nil {
		t.Fatalf("Start responder: %v", err)
	}

	anns, err := Discover(ctx, port, 1500*time.Millisecond, "127.0.0.1")
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(anns) != 1 {
		t.Fatalf("expected 1 announcement, got %d", len(anns))
	}
	if anns[0].ControllerURL != "https://127.0.0.1:8443" || anns[0].Fingerprint != "DEADBEEF" {
		t.Fatalf("unexpected announcement: %+v", anns[0])
	}

	address.Store("https://192.0.2.61:8443")
	anns, err = Discover(ctx, port, 500*time.Millisecond, "127.0.0.1")
	if err != nil || len(anns) != 1 || anns[0].ControllerURL != address.Load().(string) || anns[0].Fingerprint != "DEADBEEF" {
		t.Fatalf("address refresh failed: %+v %v", anns, err)
	}
}
