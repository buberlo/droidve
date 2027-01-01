package gateway

import (
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestClockFailure(t *testing.T) {
	for _, mode := range []string{"rollback", "error", "boundary"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Minute
			var fault error
			l, err := newLifetime(time.Hour, func() (time.Duration, error) { return now, fault })
			if err != nil || l.remaining() <= 0 {
				t.Fatal("missing initial lifetime")
			}
			switch mode {
			case "rollback":
				now--
			case "error":
				fault = errors.New("clock unavailable")
			case "boundary":
				now += time.Hour
			}
			if l.remaining() != 0 {
				t.Fatal("access did not expire")
			}
			now, fault = time.Minute, nil
			if l.remaining() != 0 {
				t.Fatal("expired grant became active")
			}
		})
	}
}

func TestSuspendExpiry(t *testing.T) {
	for _, direction := range []string{"outbound", "inbound"} {
		t.Run(direction, func(t *testing.T) {
			app, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if e != nil {
				t.Fatal(e)
			}
			defer app.Close()
			var jump atomic.Int64
			read := func() (time.Duration, error) { now, err := elapsed(); return now + time.Duration(jump.Load()), err }
			port := app.LocalAddr().(*net.UDPAddr).AddrPort().Port()
			g, network := peerWithClock(t, port, read)
			c, e := network.DialUDPAddrPort(netip.AddrPort{}, netip.AddrPortFrom(netip.MustParseAddr(Dashboard), port))
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			app.SetDeadline(time.Now().Add(4 * time.Second))
			c.SetDeadline(time.Now().Add(4 * time.Second))
			if _, e = c.Write([]byte("ping")); e != nil {
				t.Fatal(e)
			}
			var buf [64]byte
			n, addr, e := app.ReadFromUDP(buf[:])
			if e != nil || string(buf[:n]) != "ping" {
				t.Fatal("request missing", e)
			}
			if _, e = app.WriteToUDP([]byte("pong"), addr); e != nil {
				t.Fatal(e)
			}
			n, e = c.Read(buf[:])
			if e != nil || string(buf[:n]) != "pong" {
				t.Fatal("reply missing", e)
			}
			t.Log("UDP passed before simulated suspend")
			jump.Store(int64(time.Hour + time.Second))
			if direction == "inbound" {
				if _, e = c.Write([]byte("blocked")); e != nil {
					t.Fatal(e)
				}
				app.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
				n, _, e = app.ReadFromUDP(buf[:])
			} else {
				if _, e = app.WriteToUDP([]byte("blocked"), addr); e != nil {
					t.Fatal(e)
				}
				c.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
				n, e = c.Read(buf[:])
			}
			if n != 0 || e == nil || g.ctx.Err() == nil {
				t.Fatal("packet not blocked or gateway still active")
			}
			t.Log("UDP denied on first packet after simulated suspend")
		})
	}
}
