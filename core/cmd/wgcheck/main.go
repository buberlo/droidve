// wgcheck verifies a direct tunnel without installing a VPN on the Mac.
// It opens temporary TCP and UDP echo endpoints on a selected LAN address.
package main

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"

	"github.com/buberlo/droidve/internal/gateway"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	host := flag.String("host", "", "Astra LAN IP")
	local := flag.String("local", "", "Mac LAN IP")
	ca := flag.String("ca", "", "Controller CA PEM")
	via := flag.String("via", "", "Alternative UDP endpoint for a relay test")
	flag.Parse()
	ip := netip.MustParseAddr(*local)
	if !ip.IsPrivate() || !ip.Is4() {
		panic("expected a private IPv4 address")
	}
	tcp, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip.AsSlice()})
	check(e)
	defer tcp.Close()
	udp, e := net.ListenUDP("udp4", &net.UDPAddr{IP: ip.AsSlice()})
	check(e)
	defer udp.Close()
	go func() {
		for {
			c, e := tcp.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); c.SetDeadline(time.Now().Add(time.Second * 3)); io.CopyN(c, c, 16) }()
		}
	}()
	go func() {
		var b [16]byte
		for {
			n, addr, e := udp.ReadFromUDP(b[:])
			if e != nil {
				return
			}
			if n == 16 {
				udp.WriteToUDP(b[:n], addr)
			}
		}
	}()
	key, e := ecdh.X25519().GenerateKey(rand.Reader)
	check(e)
	fmt.Println(base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()))
	in := bufio.NewScanner(os.Stdin)
	if !in.Scan() {
		return
	}
	var server struct {
		PublicKey     string
		Port          uint16
		DashboardPort uint16
	}
	check(json.Unmarshal(in.Bytes(), &server))
	data, e := os.ReadFile(*ca)
	check(e)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		panic("missing CA")
	}
	if server.DashboardPort == 0 {
		server.DashboardPort = 8443
	}
	pub, e := base64.StdEncoding.DecodeString(server.PublicKey)
	check(e)
	tunnel, network, e := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr(gateway.Client)}, nil, 1280)
	check(e)
	peer := device.NewDevice(tunnel, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	defer peer.Close()
	endpoint := net.JoinHostPort(*host, fmt.Sprint(server.Port))
	if *via != "" {
		endpoint = *via
	}
	check(peer.IpcSet(fmt.Sprintf("private_key=%x\npublic_key=%x\nendpoint=%s\nallowed_ip=%s/32\nallowed_ip=%s/32\n", key.Bytes(), pub, endpoint, gateway.Dashboard, ip)))
	check(peer.Up())
	health := func() error {
		tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: gateway.Dashboard}, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return network.DialContextTCPAddrPort(ctx, netip.MustParseAddrPort(addr))
		}}
		client := http.Client{Transport: tr, Timeout: 3 * time.Second}
		r, e := client.Get("https://" + net.JoinHostPort(gateway.Dashboard, fmt.Sprint(server.DashboardPort)) + "/api/v1/health")
		if e != nil {
			return e
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return fmt.Errorf("unexpected HTTP status %d", r.StatusCode)
		}
		return nil
	}
	echo := func(proto string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var c net.Conn
		var err error
		if proto == "tcp" {
			c, err = network.DialContextTCPAddrPort(ctx, tcp.Addr().(*net.TCPAddr).AddrPort())
		} else {
			c, err = network.DialUDPAddrPort(netip.AddrPort{}, udp.LocalAddr().(*net.UDPAddr).AddrPort())
		}
		if err != nil {
			return err
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		var sent, got [16]byte
		rand.Read(sent[:])
		if _, err = c.Write(sent[:]); err != nil {
			return err
		}
		if _, err = io.ReadFull(c, got[:]); err != nil {
			return err
		}
		if got != sent {
			return fmt.Errorf("wrong reply")
		}
		return nil
	}
	check(health())
	fmt.Println("Dashboard TLS PASS")
	for _, proto := range []string{"tcp", "udp"} {
		check(echo(proto))
		fmt.Println("LAN", proto, "PASS")
	}
	fmt.Println("REVOKE")
	if !in.Scan() {
		return
	}
	if health() == nil || echo("tcp") == nil || echo("udp") == nil {
		panic("revoked client still reachable")
	}
	fmt.Println("Revocation PASS")
}
