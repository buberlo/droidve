package agent

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestDNSForward(t *testing.T) {
	listen := func() *net.UDPConn {
		s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	front, back, client := listen(), listen(), listen()
	go serveDNSForward(front, back.LocalAddr().(*net.UDPAddr))
	req := []byte{1, 2, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	client.SetDeadline(time.Now().Add(2 * time.Second))
	back.SetDeadline(time.Now().Add(2 * time.Second))
	client.WriteToUDP(req, front.LocalAddr().(*net.UDPAddr))
	var buf [512]byte
	n, peer, e := back.ReadFromUDP(buf[:])
	if e != nil || !bytes.Equal(buf[:n], req) {
		t.Fatal(e)
	}
	req[2] |= 128
	back.WriteToUDP(req, peer)
	n, _, e = client.ReadFromUDP(buf[:])
	if e != nil || !bytes.Equal(buf[:n], req) {
		t.Fatal(e)
	}
}

func TestDNSClientScope(t *testing.T) {
	for host, want := range map[string]bool{"127.0.0.1": true, "192.168.1.2": true, "10.0.1.2": true, "172.19.1.1": true, "203.0.113.1": false, "0.0.0.0": false, "8.8.8.8": false} {
		if dnsClientAllowed(net.ParseIP(host)) != want {
			t.Fatal(host)
		}
	}
}
func TestDNSListenerConflict(t *testing.T) {
	busy, e := net.ListenTCP("tcp4", &net.TCPAddr{})
	if e != nil {
		t.Fatal(e)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port
	if u, c, e := listenDNSPair(port); e == nil || u != nil || c != nil {
		t.Fatal("published partial DNS service")
	}
	u, e := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if e != nil {
		t.Fatal(e)
	}
	u.Close()
	busy.Close()
	u, c, e := listenDNSPair(port)
	if e != nil {
		t.Fatal(e)
	}
	defer u.Close()
	defer c.Close()
	if c.Addr().(*net.TCPAddr).Port != port || u.LocalAddr().(*net.UDPAddr).Port != port {
		t.Fatal("wrong DNS port")
	}
}
