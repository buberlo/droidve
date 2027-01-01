package crypto

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/buberlo/droidve/internal/tunneladdr"
)

// ServerConfig shares the active identity across the dashboard and guest ports.
// GetCertificate must also run for IP literals (no SNI), so leave Certificates empty.
func (c *ClusterTLS) ServerConfig() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		if active := c.active.Load(); active != nil {
			return active, nil
		}
		return &c.ServerCert, nil
	}}
}

// RefreshLocalIPs is called by the controller's single address watcher.
// Never take a name from a client request or a discovery message.
func (c *ClusterTLS) RefreshLocalIPs() error { return c.refreshIPs(LocalIPs()) }

func (c *ClusterTLS) refreshIPs(local []net.IP) error {
	current := c.active.Load()
	if current == nil {
		current = &c.ServerCert
	}
	leaf, err := x509.ParseCertificate(current.Certificate[0])
	if err != nil {
		return err
	}
	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback, net.ParseIP(tunneladdr.Dashboard)}
	for _, ip := range local {
		if ip.IsGlobalUnicast() {
			ips = append(ips, ip)
		}
	}
	missing := false
	for _, ip := range ips {
		if leaf.VerifyHostname(ip.String()) != nil {
			missing = true
			break
		}
	}
	if !missing {
		return nil
	}

	ca, key, _, err := loadCA(c.CACertPath, c.CAKeyPath)
	if err != nil {
		return err
	}
	if !bytes.Equal(ca.Raw, current.Certificate[len(current.Certificate)-1]) || leaf.CheckSignatureFrom(ca) != nil {
		return errors.New("controller certificate issuer changed")
	}
	serial, err := randSerial()
	if err != nil {
		return err
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: leaf.Subject, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: leaf.NotAfter, KeyUsage: leaf.KeyUsage, ExtKeyUsage: leaf.ExtKeyUsage, DNSNames: leaf.DNSNames, IPAddresses: ips}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, leaf.PublicKey, key)
	if err != nil {
		return err
	}
	nextLeaf, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	if err = nextLeaf.CheckSignatureFrom(ca); err != nil {
		return err
	}
	next := &tls.Certificate{Certificate: [][]byte{der, ca.Raw}, PrivateKey: current.PrivateKey, Leaf: nextLeaf}
	dir := filepath.Dir(c.CACertPath)
	f, err := os.CreateTemp(dir, ".server-*.crt")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = pem.Encode(f, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, "server.crt")); err != nil {
		return err
	}
	c.active.Store(next)
	return nil
}
