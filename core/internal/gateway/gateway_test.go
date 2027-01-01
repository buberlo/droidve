package gateway

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

func TestPeer(t *testing.T)      { exercisePeer(t, false) }
func TestHalfClose(t *testing.T) { exercisePeer(t, true) }
func exercisePeer(t *testing.T, half bool) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	backendClosed := make(chan error, 1)
	go func() {
		c, e := ln.Accept()
		if e == nil {
			defer c.Close()
			if half {
				c.SetDeadline(time.Now().Add(4 * time.Second))
				b, err := io.ReadAll(c)
				if err == nil && string(b) == "test" {
					c.Write([]byte("done"))
				}
				return
			}
			_, err := io.Copy(c, c)
			backendClosed <- err
		}
	}()
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	g, network := testPeerNetwork(t, port)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, e := network.DialContextTCPAddrPort(ctx, netip.AddrPortFrom(netip.MustParseAddr(Dashboard), port))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, e = c.Write([]byte("test")); e != nil {
		t.Fatal(e)
	}
	if half {
		if err := c.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		reply, err := io.ReadAll(c)
		if err != nil || string(reply) != "done" {
			t.Fatalf("missing response after request EOF: %q, %v", reply, err)
		}
		t.Log("WireGuard TCP reply after client EOF verified")
		return
	}
	buf := make([]byte, 4)
	if _, e = io.ReadFull(c, buf); e != nil || string(buf) != "test" {
		t.Fatal(e)
	}
	g.Revoke()
	// A timeout on the peer alone does not prove that the private service
	// was disconnected. Require the upstream socket to observe EOF too.
	select {
	case err := <-backendClosed:
		if err != nil {
			t.Fatalf("backend close: %v", err)
		}
		t.Log("WireGuard revocation closed the open backend stream")
	case <-time.After(2 * time.Second):
		t.Fatal("private service connection survived peer revocation")
	}
	c.SetDeadline(time.Now().Add(400 * time.Millisecond))
	c.Write([]byte("next"))
	if n, _ := c.Read(buf); n != 0 {
		t.Fatal("revoked session still active")
	}
}

func testPeerNetwork(t *testing.T, port uint16) (*Gateway, *netstack.Net) {
	return peerWithClock(t, port, elapsed)
}
func peerWithClock(t *testing.T, port uint16, read func() (time.Duration, error)) (*Gateway, *netstack.Net) {
	t.Helper()
	udp, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	wgport := uint16(udp.LocalAddr().(*net.UDPAddr).Port)
	udp.Close()
	key, e := ecdh.X25519().GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	public := base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	if _, e := Start(public, wgport, port, netip.MustParsePrefix("0.0.0.0/0"), time.Hour); e == nil {
		t.Fatal("default route accepted")
	}
	g, e := startPeer(public, wgport, port, netip.Prefix{}, time.Hour, read)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(g.Revoke)
	tunnel, network, e := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr(Client)}, nil, 1280)
	if e != nil {
		t.Fatal(e)
	}
	peer := device.NewDevice(tunnel, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(peer.Close)
	server, _ := base64.StdEncoding.DecodeString(g.PublicKey)
	e = peer.IpcSet(fmt.Sprintf("private_key=%x\npublic_key=%x\nendpoint=127.0.0.1:%d\nallowed_ip=%s/32\n", key.Bytes(), server, wgport, Dashboard))
	if e != nil {
		t.Fatal(e)
	}
	if e = peer.Up(); e != nil {
		t.Fatal(e)
	}

	return g, network
}

func TestOneWayUDP(t *testing.T) {
	if os.Getenv("DVE_LONG_UDP") != "1" {
		t.Skip("set DVE_LONG_UDP=1 for the production timeout test")
	}
	service, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer service.Close()
	port := service.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	g, network := testPeerNetwork(t, port)
	c, e := network.DialUDPAddrPort(netip.AddrPort{}, netip.AddrPortFrom(netip.MustParseAddr(Dashboard), port))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Write([]byte("subscribe")); e != nil {
		t.Fatal(e)
	}
	var buf [64]byte
	service.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, dest, e := service.ReadFromUDP(buf[:])
	if e != nil || string(buf[:n]) != "subscribe" {
		t.Fatal("subscription failed", e)
	}
	start := time.Now()
	for i := 0; i <= 13; i++ {
		if i > 0 {
			time.Sleep(5 * time.Second)
		}
		msg := fmt.Sprintf("event %d", i)
		if _, e = service.WriteToUDP([]byte(msg), dest); e != nil {
			t.Fatal(e)
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, e = c.Read(buf[:])
		if e != nil || string(buf[:n]) != msg {
			t.Fatalf("missed event %d after %s: %v", i, time.Since(start), e)
		}
		if i%2 == 0 || i == 13 {
			t.Logf("UDP event %d received after %s", i, time.Since(start).Round(time.Second))
		}
	}
	g.Revoke()
	service.WriteToUDP([]byte("revoked"), dest)
	c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, _ := c.Read(buf[:]); n != 0 {
		t.Fatal("received after revocation")
	}
	t.Log("UDP revocation verified")
}

// Exercise both directions with real UDP sockets and a shortened idle limit.
func TestDatagramIdle(t *testing.T) {
	type endpoint struct{ app, bridge *net.UDPConn }
	pair := func() endpoint {
		app, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { app.Close() })
		bridge, e := net.DialUDP("udp4", nil, app.LocalAddr().(*net.UDPAddr))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { bridge.Close() })
		return endpoint{app, bridge}
	}
	a, b := pair(), pair()
	done := make(chan struct{})
	go func() { relayDatagrams(a.bridge, b.bridge, 350*time.Millisecond); close(done) }()
	for _, direction := range [][2]endpoint{{a, b}, {b, a}} {
		src, dst := direction[0], direction[1]
		for i := 0; i < 8; i++ {
			payload := make([]byte, i)
			if _, err := src.app.WriteToUDP(payload, src.bridge.LocalAddr().(*net.UDPAddr)); err != nil {
				t.Fatal(err)
			}
			dst.app.SetReadDeadline(time.Now().Add(time.Second))
			var buf [16]byte
			n, _, err := dst.app.ReadFromUDP(buf[:])
			if err != nil || n != i {
				t.Fatalf("expected %d bytes got %d: %v", i, n, err)
			}
			time.Sleep(70 * time.Millisecond)
		}
	}
	select {
	case <-done:
		t.Fatal("expired despite recent activity")
	default:
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("idle mapping still active")
	}
}
