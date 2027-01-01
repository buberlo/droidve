package crypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/buberlo/droidve/internal/tunneladdr"
)

// ClusterTLS holds the loaded Cluster CA and Server TLS certificate.
type ClusterTLS struct {
	active        atomic.Pointer[tls.Certificate]
	CACertPath    string
	CAKeyPath     string
	ServerCert    tls.Certificate
	CAFingerprint string // uppercase colon-free SHA-256 hex of CA DER
	CACertPEM     []byte
}

// EnsureClusterTLS loads or generates a self-signed Cluster CA and server certificate in dataDir/certs.
func EnsureClusterTLS(dataDir string) (*ClusterTLS, error) {
	certDir := filepath.Join(dataDir, "certs")
	if err := os.MkdirAll(certDir, 0o700); err != nil {
		return nil, fmt.Errorf("create cert dir: %w", err)
	}

	caCertPath := filepath.Join(certDir, "ca.crt")
	caKeyPath := filepath.Join(certDir, "ca.key")
	srvCertPath := filepath.Join(certDir, "server.crt")
	srvKeyPath := filepath.Join(certDir, "server.key")

	var caCert *x509.Certificate
	var caKey *ecdsa.PrivateKey
	var caCertPEM []byte

	if fileExists(caCertPath) && fileExists(caKeyPath) {
		var err error
		caCert, caKey, caCertPEM, err = loadCA(caCertPath, caKeyPath)
		if err != nil {
			return nil, fmt.Errorf("load existing CA: %w", err)
		}
	} else {
		if fileExists(caCertPath) || fileExists(caKeyPath) || fileExists(srvCertPath) || fileExists(srvKeyPath) {
			return nil, fmt.Errorf("incomplete cluster CA, restore original certificate and key before starting")
		}
		var err error
		caCert, caKey, caCertPEM, err = generateCA(caCertPath, caKeyPath)
		if err != nil {
			return nil, fmt.Errorf("generate CA: %w", err)
		}
	}

	if !fileExists(srvCertPath) || !fileExists(srvKeyPath) {
		if err := generateServerCert(caCert, caKey, srvCertPath, srvKeyPath); err != nil {
			return nil, fmt.Errorf("generate server cert: %w", err)
		}
	}

	srvCert, err := tls.LoadX509KeyPair(srvCertPath, srvKeyPath)
	if err != nil {
		return nil, fmt.Errorf("load server key pair: %w", err)
	}

	// Workers receive the CA fingerprint in the join URI and need its DER to verify the leaf.
	if len(srvCert.Certificate) == 1 {
		srvCert.Certificate = append(srvCert.Certificate, caCert.Raw)
	}

	sum := sha256.Sum256(caCert.Raw)
	fp := strings.ToUpper(hex.EncodeToString(sum[:]))

	return &ClusterTLS{
		CACertPath:    caCertPath,
		CAKeyPath:     caKeyPath,
		ServerCert:    srvCert,
		CAFingerprint: fp,
		CACertPEM:     caCertPEM,
	}, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func generateCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}

	serial, err := randSerial()
	if err != nil {
		return nil, nil, nil, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "DroidVE Cluster CA",
			Organization: []string{"DroidVE"},
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, nil, nil, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, nil, nil, err
	}
	return cert, key, certPEM, nil
}

func loadCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, nil, err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, nil, nil, fmt.Errorf("invalid CA cert PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, nil, err
	}

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, nil, err
	}
	kblock, _ := pem.Decode(keyPEM)
	if kblock == nil {
		return nil, nil, nil, fmt.Errorf("invalid CA key PEM")
	}
	key, err := x509.ParseECPrivateKey(kblock.Bytes)
	if err != nil {
		return nil, nil, nil, err
	}
	return cert, key, certPEM, nil
}

func generateServerCert(caCert *x509.Certificate, caKey *ecdsa.PrivateKey, certPath, keyPath string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := randSerial()
	if err != nil {
		return err
	}

	dnsNames := []string{"localhost", "droidve.local"}
	if hn, err := os.Hostname(); err == nil && hn != "" {
		dnsNames = append(dnsNames, hn, hn+".local")
	}

	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1"), net.ParseIP(tunneladdr.Dashboard)}
	for _, ip := range LocalIPs() {
		ips = append(ips, ip)
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "DroidVE Controller",
			Organization: []string{"DroidVE"},
		},
		NotBefore:   time.Now().Add(-1 * time.Hour),
		NotAfter:    time.Now().Add(5 * 365 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    dnsNames,
		IPAddresses: ips,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, keyPEM, 0o600)
}

func randSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

// LocalIPs returns non-loopback local IPv4/IPv6 addresses for certificate SANs and LAN discovery.
// On Android 11+ where netlink access (net.Interfaces) may fail with EACCES/EPERM, it falls back
// to UDP route probing so LAN IP detection never fails.
func LocalIPs() []net.IP {
	var out []net.IP
	seen := make(map[string]bool)
	addIP := func(ip net.IP) {
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return
		}
		key := ip.String()
		if !seen[key] {
			seen[key] = true
			out = append(out, ip)
		}
	}

	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				var ip net.IP
				switch v := a.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				addIP(ip)
			}
		}
	}

	if len(out) == 0 {
		if ip := udpDialLocalIP(); ip != nil {
			addIP(ip)
		}
	}
	return out
}

// udpDialLocalIP asks the OS routing table which local IPv4 address would be used
// to reach LAN or internet targets without sending any network packets.
// Works reliably on Android 11+ where net.Interfaces() is blocked by SELinux netlink rules.
func udpDialLocalIP() net.IP {
	targets := []string{"192.168.1.1:80", "10.0.0.1:80", "172.16.0.1:80", "8.8.8.8:80"}
	for _, target := range targets {
		conn, err := net.DialTimeout("udp4", target, 200*time.Millisecond)
		if err != nil {
			continue
		}
		localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()
		if ok && localAddr != nil && localAddr.IP != nil {
			if v4 := localAddr.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsUnspecified() {
				return v4
			}
		}
	}
	return nil
}

// PreferredLANIP picks the best non-loopback IPv4 address for advertising the controller on LAN.
func PreferredLANIP() string {
	for _, ip := range LocalIPs() {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	if ip := udpDialLocalIP(); ip != nil {
		return ip.String()
	}
	return "127.0.0.1"
}

// RandomHex generates n random bytes encoded as hex (2*n characters).
func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}

// RandomPairingCode generates a cryptographically random 6-digit numeric pairing code.
func RandomPairingCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// HashToken returns the SHA-256 hex digest of a secret token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// HashPassword hashes a password using iterated SHA-256 with a random 16-byte salt (pure Go stdlib).
func HashPassword(password string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	derived := derivePasswordKey(password, salt)
	return fmt.Sprintf("sha256-iter100000$%s$%s", hex.EncodeToString(salt), hex.EncodeToString(derived))
}

// VerifyPassword compares a plaintext password against a HashPassword string in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "sha256-iter100000" {
		return false
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	actual := derivePasswordKey(password, salt)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func derivePasswordKey(password string, salt []byte) []byte {
	buf := make([]byte, 0, len(salt)+len(password))
	buf = append(buf, salt...)
	buf = append(buf, []byte(password)...)
	sum := sha256.Sum256(buf)
	for i := 0; i < 100000; i++ {
		h := sha256.New()
		h.Write(sum[:])
		h.Write(salt)
		copy(sum[:], h.Sum(nil))
	}
	out := make([]byte, len(sum))
	copy(out, sum[:])
	return out
}

// FormatFingerprint formats a hex SHA-256 fingerprint with colons for display.
func FormatFingerprint(fp string) string {
	clean := strings.ToUpper(strings.ReplaceAll(fp, ":", ""))
	if len(clean) < 2 {
		return clean
	}
	var b strings.Builder
	for i := 0; i < len(clean); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		end := i + 2
		if end > len(clean) {
			end = len(clean)
		}
		b.WriteString(clean[i:end])
	}
	return b.String()
}
