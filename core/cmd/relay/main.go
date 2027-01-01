// relay is a single-session WireGuard transport for a self-hosted TLS server.
package main

import (
	"flag"
	"github.com/buberlo/droidve/internal/relay"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:9443", "HTTPS listener")
	udp := flag.String("udp", "127.0.0.1:51831", "UDP listener for one WireGuard client")
	cert := flag.String("cert", "", "TLS certificate chain")
	key := flag.String("key", "", "TLS private key")
	secret := flag.String("token-file", "", "Private relay token file")
	flag.Parse()
	raw, e := os.ReadFile(*secret)
	token := strings.TrimSpace(string(raw))
	if e != nil || len(token) < 32 || *cert == "" || *key == "" {
		log.Fatal("Provide a certificate, private key and random token of at least 32 characters")
	}
	mux := http.NewServeMux()
	mux.Handle("/wireguard", relay.Handler(token, *udp))
	s := http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 6 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(s.ListenAndServeTLS(*cert, *key))
}
