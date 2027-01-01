package gateway

import (
	"net/netip"
	"testing"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

func TestWebDestinations(t *testing.T) {
	for _, tc := range []struct {
		ip   string
		port uint16
		want string
	}{
		{"192.168.127.1", 53, "1.1.1.1:53"},
		{"192.168.127.1", 80, ""},
		{"127.0.0.1", 443, ""},
		{"0.0.0.1", 80, ""},
		{"169.254.169.254", 80, ""},
		{"10.0.0.1", 80, ""},
		{"172.16.0.1", 443, ""},
		{"192.168.178.50", 443, ""},
		{"100.64.0.1", 443, ""},
		{"224.0.0.251", 80, ""},
		{"1.1.1.1", 8443, ""},
		{"1.1.1.1", 443, "1.1.1.1:443"},
	} {
		id := stack.TransportEndpointID{RemoteAddress: tcpip.AddrFrom4(guest), LocalAddress: tcpip.AddrFrom4(netip.MustParseAddr(tc.ip).As4()), LocalPort: tc.port}
		if got := webTarget(id); got != tc.want {
			t.Errorf("%v returned %s", tc, got)
		}
		id.RemoteAddress = tcpip.AddrFrom4(router)
		if webTarget(id) != "" {
			t.Error("wrong source accepted")
		}
	}
}

func TestUMLAddressResolution(t *testing.T) {
	if arpReply(make([]byte, 41)) != nil {
		t.Fatal("short packet accepted")
	}
	q := make([]byte, 42)
	q[12] = 8
	q[13] = 6
	q[21] = 1
	copy(q[38:], router[:])
	copy(q[28:], guest[:])
	r := arpReply(q)
	if len(r) != 42 || r[21] != 2 || [4]byte(r[28:32]) != router || [4]byte(r[38:]) != guest {
		t.Fatal("wrong gateway reply")
	}
	copy(q[38:], guest[:])
	if arpReply(q) != nil {
		t.Fatal("answered for another address")
	}
}
