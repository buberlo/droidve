package crypto

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveAddressRefresh(t *testing.T) {
	dir := t.TempDir()
	cluster, err := EnsureClusterTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(cluster.CACertPEM)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	srv.TLS = cluster.ServerConfig()
	// httptest inserts a default certificate when Certificates is empty.
	listener := tls.NewListener(srv.Listener, srv.TLS)
	go srv.Config.Serve(listener)
	defer srv.Config.Close()
	dial := func(host string) []byte {
		t.Helper()
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", listener.Addr().String(), &tls.Config{RootCAs: roots, ServerName: host})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		return conn.ConnectionState().PeerCertificates[0].Raw
	}
	original := dial("127.0.0.1")
	addr := []net.IP{net.ParseIP("192.0.2.61")}
	if err = cluster.refreshIPs(addr); err != nil {
		t.Fatal(err)
	}
	updated := dial("192.0.2.61")
	if bytes.Equal(original, updated) {
		t.Fatal("missing replacement")
	}
	if err = cluster.refreshIPs(nil); err != nil {
		t.Fatal(err)
	}
	if err = cluster.refreshIPs(addr); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"127.0.0.1", "192.0.2.61", "10.210.77.1"} {
		if !bytes.Equal(updated, dial(host)) {
			t.Fatal("unexpected rotation")
		}
	}
	reload, err := EnsureClusterTLS(dir)
	if err != nil || reload.CAFingerprint != cluster.CAFingerprint || !bytes.Equal(updated, reload.ServerCert.Certificate[0]) {
		t.Fatal("identity did not persist", err)
	}
	if err = os.Rename(cluster.CAKeyPath, filepath.Join(dir, "offline.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureClusterTLS(dir); err == nil {
		t.Fatal("incomplete CA replaced during restart")
	}
	if cluster.refreshIPs([]net.IP{net.ParseIP("192.0.2.62")}) == nil {
		t.Fatal("missing signing key ignored")
	}
	if !bytes.Equal(updated, dial("192.0.2.61")) {
		t.Fatal("failed refresh changed live certificate")
	}
}
