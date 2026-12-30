package agent

import (
	"crypto/tls"
	"crypto/x509"
	"testing"

	cluster "github.com/buberlo/droidve/internal/crypto"
)

func TestPinnedControllerChain(t *testing.T) {
	first, err := cluster.EnsureClusterTLS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other, err := cluster.EnsureClusterTLS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	parse := func(raw []byte) *x509.Certificate {
		c, err := x509.ParseCertificate(raw)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a := &Agent{}
	a.state.CAFingerprint = first.CAFingerprint
	a.state.ControllerURL = "https://127.0.0.1:8443"
	var cs tls.ConnectionState
	for _, raw := range first.ServerCert.Certificate {
		cs.PeerCertificates = append(cs.PeerCertificates, parse(raw))
	}
	if err := a.tlsConfig().VerifyConnection(cs); err != nil {
		t.Fatal(err)
	}
	a.state.ControllerURL = "https://wrong.invalid"
	if a.tlsConfig().VerifyConnection(cs) == nil {
		t.Fatal("accepted incorrect host")
	}
	a.state.ControllerURL = "https://127.0.0.1:8443"
	cs.PeerCertificates[0] = parse(other.ServerCert.Certificate[0])
	if a.tlsConfig().VerifyConnection(cs) == nil {
		t.Fatal("accepted unrelated leaf beside pinned CA")
	}
}
