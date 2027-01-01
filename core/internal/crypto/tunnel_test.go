package crypto

import (
	"bytes"
	"crypto/x509"
	"testing"

	"github.com/buberlo/droidve/internal/tunneladdr"
)

func TestDashboardTunnelIdentity(t *testing.T) {
	dir := t.TempDir()
	cluster, err := EnsureClusterTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cluster.CACertPEM) {
		t.Fatal("missing cluster CA")
	}
	der := cluster.ServerCert.Certificate[0]
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"localhost", "127.0.0.1", "::1", tunneladdr.Dashboard} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host}); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
	if leaf.VerifyHostname("unrelated.invalid") == nil {
		t.Error("accepted unrelated host")
	}
	again, err := EnsureClusterTLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(der, again.ServerCert.Certificate[0]) {
		t.Error("server certificate changed on reload")
	}
}
