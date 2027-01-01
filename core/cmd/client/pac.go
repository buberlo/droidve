package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Never resolve arbitrary hostnames to decide whether to tunnel them. The
// CONNECT handler independently enforces the destination and port policy.
func browserPolicy(listener, host string, subnet netip.Prefix) http.HandlerFunc {
	literal, _ := json.Marshal(strings.ToLower(host))
	route, _ := json.Marshal("PROXY " + listener)
	var network uint32
	bits := 0
	if subnet.IsValid() {
		for _, b := range subnet.Addr().As4() {
			network = network<<8 | uint32(b)
		}
		bits = subnet.Bits()
	}
	body := fmt.Sprintf(`function FindProxyForURL(url,host) {
  host=host.toLowerCase();
  var proxy=%s;
  if (host===%s) return proxy;
  var bits=%d;
  if (bits && /^[0-9]+(\.[0-9]+){3}$/.test(host)) {
    var parts=host.split("."), ip=0;
    for (var i=0;i<4;i++) {
      if (+parts[i]>255 || String(+parts[i])!==parts[i]) return "DIRECT";
      ip=ip*256+(+parts[i]);
    }
    if ((ip >>> (32-bits))===(%d >>> (32-bits))) return proxy;
  }
  return "DIRECT";
}
`, route, literal, bits, network)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != listener || r.RequestURI != "/proxy.pac" || r.Header.Get("Origin") != "" {
			http.Error(w, "destination denied", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fmt.Fprint(w, body)
	}
}
