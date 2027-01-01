package gateway

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

var router = [4]byte{192, 168, 127, 1}
var guest = [4]byte{192, 168, 127, 2}
var routerMAC = [6]byte{2, 0, 0, 0, 127, 1}

func webTarget(id stack.TransportEndpointID) string {
	ip := netip.AddrFrom4(id.LocalAddress.As4())
	if id.RemoteAddress.As4() != guest {
		return ""
	}
	if ip.As4() == router && id.LocalPort == 53 {
		return "1.1.1.1:53"
	}
	if id.LocalPort != 80 && id.LocalPort != 443 {
		return ""
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.As4()[0] == 0 || ip.As4()[0] >= 240 || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || netip.MustParsePrefix("198.18.0.0/15").Contains(ip) {
		return ""
	}
	return netip.AddrPortFrom(ip, id.LocalPort).String()
}

// UML's BESS transport exchanges one Ethernet frame per Unix packet.
func OpenUML(dir string) (func(), error) {
	path := filepath.Join(dir, "net.sock")
	os.Remove(path)
	os.Remove(filepath.Join(dir, "guest.sock"))
	l, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: path, Net: "unixpacket"})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			c, e := l.AcceptUnix()
			if e != nil {
				return
			}
			serveUML(ctx, c)
			c.Close()
		}
	}()
	return func() { cancel(); l.Close() }, nil
}

func arpReply(in []byte) []byte {
	if len(in) < 42 || binary.BigEndian.Uint16(in[12:]) != 0x806 || binary.BigEndian.Uint16(in[20:]) != 1 || [4]byte(in[38:42]) != router {
		return nil
	}
	reply := make([]byte, 42)
	copy(reply, in[6:12])
	copy(reply[6:], routerMAC[:])
	copy(reply[12:], []byte{8, 6, 0, 1, 8, 0, 6, 4, 0, 2})
	copy(reply[22:], routerMAC[:])
	copy(reply[28:], router[:])
	copy(reply[32:], in[22:32])
	return reply
}

func serveUML(ctx context.Context, c *net.UnixConn) {
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	g := &Gateway{events: make(chan tun.Event, 1), link: channel.New(128, 1500, ""), slots: make(chan struct{}, 64)}
	g.ctx, g.cancel = context.WithCancel(ctx)
	if g.attach(webTarget) != nil {
		return
	}
	defer g.Close()
	var started bool
	for {
		raw := make([]byte, 2048)
		n, e := c.Read(raw)
		if e != nil {
			return
		}
		if n < 14 {
			continue
		}
		in := raw[:n]
		if reply := arpReply(in); reply != nil {
			c.Write(reply)
			continue
		}
		if n < 34 || binary.BigEndian.Uint16(in[12:]) != 0x800 || in[14]>>4 != 4 || [4]byte(in[26:30]) != guest {
			continue
		}
		if !started {
			started = true
			mac := [6]byte(in[6:12])
			go func() {
				b := make([]byte, 2048)
				copy(b, mac[:])
				copy(b[6:], routerMAC[:])
				b[12] = 8
				sizes := make([]int, 1)
				for {
					if _, e := g.Read([][]byte{b}, sizes, 14); e != nil {
						return
					}
					c.SetWriteDeadline(time.Now().Add(5 * time.Second))
					if _, e := c.Write(b[:14+sizes[0]]); e != nil {
						c.Close()
						return
					}
				}
			}()
		}
		p := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(in[14:])})
		g.link.InjectInbound(ipv4.ProtocolNumber, p)
		p.DecRef()
	}
}
