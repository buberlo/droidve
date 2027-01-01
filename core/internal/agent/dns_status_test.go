package agent

import (
	"io"
	"net"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestDNSForwardingReport(t *testing.T) {
	udp, tcp, e := listenDNSPair(0)
	if e != nil {
		t.Fatal(e)
	}
	defer udp.Close()
	defer tcp.Close()
	port := tcp.Addr().(*net.TCPAddr).Port
	a := &Agent{lanProxies: map[string][]io.Closer{}}
	items := []protocol.InstanceInfo{{ID: "fixture", Status: "RUNNING", Ports: []protocol.PortMapping{{Name: "dns", Protocol: "udp", Guest: 15650, LAN: port}, {Name: "dns", Protocol: "tcp", Guest: 15650, LAN: port}}}}
	check := func(want string) {
		t.Helper()
		a.reportDNSForwarding(items)
		if items[0].DNSForwarding != want {
			t.Fatalf("expected %q, got %q", want, items[0].DNSForwarding)
		}
	}
	check("disabled")
	a.cfg.EnableLANProxy = true
	check("unavailable")
	a.lanProxies["fixture"] = []io.Closer{udp}
	check("unavailable")
	a.lanProxies["fixture"] = []io.Closer{udp, tcp}
	check("listening")
	a.stopLANProxies("fixture")
	check("unavailable")
	items[0].Status = "STOPPED"
	check("")
	items[0].Status = "RUNNING"
	items[0].Ports[0].LAN = 0
	items[0].Ports[1].LAN = 0
	check("")
}
