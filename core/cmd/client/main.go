// Command client opens an ephemeral WireGuard peer and a loopback-only
// CONNECT proxy. Browser TLS and login remain end-to-end.
package main

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"flag"
	"fmt"
	"github.com/buberlo/droidve/internal/streambridge"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/gateway"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}

func target(authority, host string, dashboard netip.AddrPort, subnet netip.Prefix) (netip.AddrPort, bool) {
	if strings.EqualFold(authority, net.JoinHostPort(host, fmt.Sprint(dashboard.Port()))) {
		return dashboard, true
	}
	a, e := netip.ParseAddrPort(authority)
	return a, e == nil && a.Port() != 0 && subnet.Contains(a.Addr())
}

func main() {
	host := flag.String("host", "", "server address as shown in the HTTPS dashboard")
	ca := flag.String("ca", "", "trusted controller CA PEM")
	direct := flag.String("direct", "", "direct WireGuard endpoint (IPv4:port)")
	relay := flag.String("relay", "", "optional relay endpoint (IPv4:port)")
	lan := flag.String("lan", "", "authorized private IPv4 subnet")
	httpsPort := flag.Uint("dashboard-port", 8443, "HTTPS port of the Android controller")
	pac := flag.Bool("pac", false, "serve browser split routing at /proxy.pac on the loopback proxy")
	bind := flag.Uint("port", 18843, "loopback proxy port")
	flag.Parse()
	if *httpsPort == 0 || *httpsPort > 65535 || *bind > 65535 || *host == "" || strings.ContainsAny(*host, "/\\:@ \r\n") {
		log.Fatal("invalid host or port")
	}
	dashboard := netip.AddrPortFrom(netip.MustParseAddr(gateway.Dashboard), uint16(*httpsPort))
	var subnet netip.Prefix
	if *lan != "" {
		var e error
		subnet, e = netip.ParsePrefix(*lan)
		if e != nil || !subnet.Addr().Is4() || !subnet.Addr().IsPrivate() || subnet.Bits() < 16 || subnet.Masked() != subnet {
			log.Fatal("invalid private subnet")
		}
	}
	endpoints := []string{*direct}
	if *relay != "" {
		endpoints = append(endpoints, *relay)
	}
	for _, s := range endpoints {
		a, e := netip.ParseAddrPort(s)
		if e != nil || !a.Addr().Is4() || a.Port() == 0 {
			log.Fatal("invalid UDP endpoint")
		}
	}
	roots := x509.NewCertPool()
	data, e := os.ReadFile(*ca)
	check(e)
	if !roots.AppendCertsFromPEM(data) {
		log.Fatal("invalid server CA")
	}
	key, e := ecdh.X25519().GenerateKey(rand.Reader)
	check(e)
	fmt.Println("Client public key:", base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()))
	fmt.Println("Enter server public key")
	line, e := bufio.NewReader(os.Stdin).ReadString('\n')
	check(e)
	pub, e := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
	if e != nil || len(pub) != 32 {
		log.Fatal("invalid public key")
	}
	tunnel, network, e := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr(gateway.Client)}, nil, 1280)
	check(e)
	peer := device.NewDevice(tunnel, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	defer peer.Close()
	config := fmt.Sprintf("private_key=%x\npublic_key=%x\nendpoint=%s\nallowed_ip=%s/32\n", key.Bytes(), pub, *direct, gateway.Dashboard)
	if subnet.IsValid() {
		config += "allowed_ip=" + subnet.String() + "\n"
	}
	check(peer.IpcSet(config))
	check(peer.Up())
	dial := func(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
		return network.DialContextTCPAddrPort(ctx, dst)
	}
	transport := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: *host, MinVersion: tls.VersionTLS12}, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dial(ctx, dashboard)
	}}
	probe := &http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	listener, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *bind))
	check(e)
	defer listener.Close()
	fmt.Println("CONNECT proxy", listener.Addr())
	var policy http.HandlerFunc
	if *pac {
		policy = browserPolicy(listener.Addr().String(), *host, subnet)
		fmt.Printf("Browser configuration http://%s/proxy.pac\n", listener.Addr())
	}
	go func() {
		idx := 0
		previous := ""
		for {
			r, e := probe.Get("https://" + net.JoinHostPort(*host, fmt.Sprint(*httpsPort)) + "/api/v1/health")
			ok := e == nil && r.StatusCode == 200
			if r != nil {
				r.Body.Close()
			}
			if ok {
				if endpoints[idx] != previous {
					fmt.Println("Connected via", []string{"direct", "relay"}[idx])
					previous = endpoints[idx]
				}
				time.Sleep(8 * time.Second)
				continue
			}
			if previous != "" {
				fmt.Println("Tunnel unavailable")
				previous = ""
			}
			if len(endpoints) > 1 {
				idx = 1 - idx
				check(peer.IpcSet(fmt.Sprintf("public_key=%x\nendpoint=%s\n", pub, endpoints[idx])))
			}
			time.Sleep(time.Second)
		}
	}()
	server := http.Server{ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if policy != nil && r.Method == "GET" {
			policy(w, r)
			return
		}
		dst, ok := target(r.Host, *host, dashboard, subnet)
		if !ok || r.Method != "CONNECT" || r.Header.Get("Origin") != "" {
			http.Error(w, "destination denied", 403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		upstream, e := dial(ctx, dst)
		if e != nil {
			http.Error(w, "tunnel unavailable", 502)
			return
		}
		defer upstream.Close()
		local, rw, e := w.(http.Hijacker).Hijack()
		if e != nil {
			return
		}
		defer local.Close()
		if _, e = io.WriteString(local, "HTTP/1.1 200 Connection Established\r\n\r\n"); e != nil {
			return
		}
		streambridge.Relay(local, rw.Reader, upstream)
	})}
	check(server.Serve(listener))
}
