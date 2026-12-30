package crypto

import (
	"strings"
	"testing"
)

func TestClusterTLSAndPersistence(t *testing.T) {
	dir := t.TempDir()
	tls1, err := EnsureClusterTLS(dir)
	if err != nil {
		t.Fatalf("EnsureClusterTLS initial: %v", err)
	}
	if len(tls1.CAFingerprint) != 64 {
		t.Fatalf("expected 64-char hex SHA-256 fingerprint, got %q", tls1.CAFingerprint)
	}
	if len(tls1.ServerCert.Certificate) == 0 {
		t.Fatalf("expected server certificate")
	}

	// Reloading from the same data dir must preserve the CA fingerprint
	tls2, err := EnsureClusterTLS(dir)
	if err != nil {
		t.Fatalf("EnsureClusterTLS reload: %v", err)
	}
	if tls1.CAFingerprint != tls2.CAFingerprint {
		t.Fatalf("CA fingerprint changed across reload: %s vs %s", tls1.CAFingerprint, tls2.CAFingerprint)
	}
}

func TestPasswordHashing(t *testing.T) {
	hash := HashPassword("s3cr3t-pass!")
	if !VerifyPassword("s3cr3t-pass!", hash) {
		t.Fatalf("expected valid password to verify")
	}
	if VerifyPassword("wrong-pass", hash) {
		t.Fatalf("expected wrong password to fail")
	}
}

func TestGenerateQRSVG(t *testing.T) {
	uri := "droidve://join?url=https%3A%2F%2F192.168.1.10%3A8443&code=123456&fp=ABCDEF"
	svg, err := GenerateQRSVG(uri)
	if err != nil {
		t.Fatalf("GenerateQRSVG: %v", err)
	}
	if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("unexpected SVG format: %q", svg[:min(40, len(svg))])
	}
	if !strings.Contains(svg, `<path fill="#0f172a" d="M`) {
		t.Fatalf("expected QR module path inside SVG")
	}
}
