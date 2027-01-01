// Package gateway terminates an opt-in WireGuard peer in a userspace TCP/IP
// stack. No VPN permission, root, kernel routing changes or default route.
package gateway

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"github.com/buberlo/droidve/internal/streambridge"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/tunneladdr"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

const Client = tunneladdr.Client
const Dashboard = tunneladdr.Dashboard

type Gateway struct {
	life      *lifetime
	ctx       context.Context
	cancel    context.CancelFunc
	wg        *device.Device
	stack     *stack.Stack
	link      *channel.Endpoint
	events    chan tun.Event
	subnet    netip.Prefix
	port      uint16
	slots     chan struct{}
	stop      sync.Once
	PublicKey string
}

func (g *Gateway) File() *os.File           { return nil }
func (g *Gateway) Name() (string, error)    { return "DroidVE", nil }
func (g *Gateway) MTU() (int, error)        { return 1280, nil }
func (g *Gateway) BatchSize() int           { return 1 }
func (g *Gateway) Events() <-chan tun.Event { return g.events }
func (g *Gateway) Read(bufs [][]byte, sizes []int, off int) (int, error) {
	pkt := g.link.ReadContext(g.ctx)
	if pkt == nil {
		return 0, os.ErrClosed
	}
	defer pkt.DecRef()
	if g.denied() {
		return 0, os.ErrClosed
	}
	v := pkt.ToView()
	defer v.Release()
	if v.Size() > len(bufs[0])-off {
		return 0, io.ErrShortBuffer
	}
	sizes[0] = copy(bufs[0][off:], v.AsSlice())
	return 1, nil
}
func (g *Gateway) Write(bufs [][]byte, off int) (int, error) {
	for _, b := range bufs {
		if g.denied() {
			return len(bufs), nil
		}
		if len(b) < off+20 || b[off]>>4 != 4 {
			continue
		}
		addr := netip.AddrFrom4([4]byte(b[off+16 : off+20]))
		if addr.String() != Dashboard && !g.subnet.Contains(addr) {
			continue
		}
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b[off:])})
		g.link.InjectInbound(ipv4.ProtocolNumber, pkt)
		pkt.DecRef()
	}
	return len(bufs), nil
}
func (g *Gateway) Close() error {
	g.stop.Do(func() { g.cancel(); close(g.events); g.stack.Close(); g.link.Close() })
	return nil
}
func (g *Gateway) Revoke() { g.wg.Close() }
func (g *Gateway) target(id stack.TransportEndpointID) string {
	ip := netip.AddrFrom4(id.LocalAddress.As4())
	if ip.String() == Dashboard {
		if id.LocalPort != g.port {
			return ""
		}
		ip = netip.MustParseAddr("127.0.0.1")
	} else if !g.subnet.Contains(ip) || !ip.IsPrivate() || ip.IsLoopback() {
		return ""
	}
	return netip.AddrPortFrom(ip, id.LocalPort).String()
}
func (g *Gateway) bridge(front net.Conn, proto, target string) {
	defer front.Close()
	if g.denied() {
		return
	}
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		return
	}
	back, e := (&net.Dialer{Timeout: 6 * time.Second}).DialContext(g.ctx, proto, target)
	if e != nil {
		return
	}
	defer back.Close()
	stop := context.AfterFunc(g.ctx, func() { front.Close(); back.Close() })
	defer stop()
	if proto == "tcp" {
		streambridge.Relay(front, front, back)
		return
	}
	relayDatagrams(front, back, time.Minute)
}

// A subscription can send a single request followed by a long stream of
// responses. Expire the mapping only when both directions are idle.
func relayDatagrams(front, back net.Conn, idle time.Duration) {
	refresh := func() bool {
		deadline := time.Now().Add(idle)
		return front.SetDeadline(deadline) == nil && back.SetDeadline(deadline) == nil
	}
	if !refresh() {
		return
	}
	pump := func(dst, src net.Conn) {
		buf := make([]byte, 65535)
		for {
			n, err := src.Read(buf)
			if err != nil || !refresh() {
				return
			}
			if sent, err := dst.Write(buf[:n]); err != nil || sent != n {
				return
			}
		}
	}
	done := make(chan struct{})
	go func() {
		pump(front, back)
		front.Close()
		back.Close()
		close(done)
	}()
	pump(back, front)
	front.Close()
	back.Close()
	<-done
}

func Start(peer string, listen, port uint16, subnet netip.Prefix, duration time.Duration) (*Gateway, error) {
	return startPeer(peer, listen, port, subnet, duration, elapsed)
}
func startPeer(peer string, listen, port uint16, subnet netip.Prefix, duration time.Duration, read func() (time.Duration, error)) (*Gateway, error) {
	if duration <= 0 || duration > time.Hour {
		return nil, fmt.Errorf("invalid access lifetime")
	}
	life, err := newLifetime(duration, read)
	if err != nil {
		return nil, fmt.Errorf("cannot read elapsed time")
	}
	if subnet.IsValid() && (!subnet.Addr().Is4() || !subnet.Addr().IsPrivate() || subnet.Bits() < 16 || subnet.Contains(netip.MustParseAddr(Client))) {
		return nil, fmt.Errorf("choose a private IPv4 LAN prefix /16 to /32 outside the VPN")
	}
	pub, e := base64.StdEncoding.DecodeString(peer)
	if e != nil || len(pub) != 32 || listen < 1024 || port == 0 {
		return nil, fmt.Errorf("invalid peer key or port")
	}
	key, e := ecdh.X25519().GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	remote, e := ecdh.X25519().NewPublicKey(pub)
	if e != nil {
		return nil, e
	}
	if _, e = key.ECDH(remote); e != nil {
		return nil, fmt.Errorf("invalid peer key")
	}
	g := &Gateway{life: life, events: make(chan tun.Event, 1), link: channel.New(256, 1280, ""), subnet: subnet, port: port, slots: make(chan struct{}, 128), PublicKey: base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())}
	g.ctx, g.cancel = context.WithCancel(context.Background())
	if err := g.attach(g.target); err != nil {
		return nil, err
	}
	g.wg = device.NewDevice(g, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	config := fmt.Sprintf("private_key=%x\nlisten_port=%d\npublic_key=%x\nallowed_ip=%s/32\n", key.Bytes(), listen, pub, Client)
	if g.wg.IpcSet(config) != nil || g.wg.Up() != nil {
		g.Revoke()
		return nil, fmt.Errorf("cannot start WireGuard on UDP %d", listen)
	}
	return g, nil
}

func (g *Gateway) attach(targetFor func(stack.TransportEndpointID) string) error {
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	g.stack = s
	if s.CreateNIC(1, g.link) != nil || s.SetPromiscuousMode(1, true) != nil || s.SetSpoofing(1, true) != nil {
		g.Close()
		return fmt.Errorf("cannot attach network stack")
	}
	s.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: 1}})
	tf := tcp.NewForwarder(s, 0, 128, func(r *tcp.ForwarderRequest) {
		target := targetFor(r.ID())
		if target == "" {
			r.Complete(true)
			return
		}
		var q waiter.Queue
		ep, err := r.CreateEndpoint(&q)
		r.Complete(err != nil)
		if err != nil {
			return
		}
		go g.bridge(gonet.NewTCPConn(&q, ep), "tcp", target)
	})
	uf := udp.NewForwarder(s, func(r *udp.ForwarderRequest) {
		target := targetFor(r.ID())
		if target == "" {
			return
		}
		var q waiter.Queue
		ep, err := r.CreateEndpoint(&q)
		if err != nil {
			return
		}
		go g.bridge(gonet.NewUDPConn(&q, ep), "udp", target)
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tf.HandlePacket)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, uf.HandlePacket)
	return nil
}
