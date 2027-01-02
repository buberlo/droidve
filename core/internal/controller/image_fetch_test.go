package controller

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/imagestore"
)

func TestNewLeavesProcessTempDirAlone(t *testing.T) {
	before := os.Getenv("TMPDIR")
	srv := newDownloadTestServer(t, "", "", "")
	if srv == nil {
		t.Fatal("controller.New returned nil")
	}
	if got := os.Getenv("TMPDIR"); got != before {
		t.Fatalf("controller.New changed TMPDIR from %q to %q", before, got)
	}
	if _, err := os.Stat(os.TempDir()); err != nil {
		t.Fatalf("process temp dir is unusable after controller.New: %v", err)
	}
}

func TestCatalogueDownloadPins(t *testing.T) {
	srv := newDownloadTestServer(t, "", "", "")
	for _, name := range []string{"gitea", "llama-cpp", "debian-shell"} {
		app, ok := srv.findAppliance(name)
		if !ok {
			t.Fatalf("missing catalogue entry %s", name)
		}
		if app.Image.Download == "" || app.Image.SHA256 == "" || app.Image.Size <= 0 {
			t.Fatalf("%s is missing download metadata: %+v", name, app.Image)
		}
		filename, ok := controllerImageFilename(app.Image.URL)
		if !ok {
			filename = app.Image.Local
		}
		spec, err := srv.lookupImageDownload(strings.ReplaceAll(filename, "{arch}", "arm64"))
		if err != nil {
			t.Fatalf("%s lookup: %v", name, err)
		}
		if spec.SHA256 != app.Image.SHA256 || !strings.HasPrefix(spec.URL, "https://github.com/buberlo/droidve/releases/download/") {
			t.Fatalf("%s unexpected download spec: %+v", name, spec)
		}
	}
}

func TestImageDownloadSuccess(t *testing.T) {
	payload := []byte("verified-gitea-fixture-image")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var hits int
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		serveRange(w, r, payload)
	}))
	defer origin.Close()

	srv, filename := fixtureController(t, payload, digest, origin.URL)
	if err := srv.ensureControllerImage(context.Background(), filename); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(srv.applianceDir, filename))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("stored image %q", got)
	}
	if hits == 0 {
		t.Fatal("expected a release download")
	}
	if err := srv.ensureControllerImage(context.Background(), filename); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("cached image re-downloaded: hits=%d", hits)
	}
}

func TestImageDownloadChecksumMismatch(t *testing.T) {
	payload := []byte("expected-bytes")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tampered-bytes"))
	}))
	defer origin.Close()

	srv, filename := fixtureController(t, payload, digest, origin.URL)
	err := srv.ensureControllerImage(context.Background(), filename)
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected checksum mismatch, got %v", err)
	}
	if _, _, found := srv.locateImage(filename); found {
		t.Fatal("mismatched image was stored")
	}
}

func TestImageDownloadMissingNetwork(t *testing.T) {
	payload := []byte("offline-fixture")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	srv, filename := fixtureController(t, payload, digest, "http://127.0.0.1:1")
	err := srv.ensureControllerImage(context.Background(), filename)
	if err == nil || !strings.Contains(err.Error(), "offline") || !strings.Contains(err.Error(), "retry") {
		t.Fatalf("expected offline retry message, got %v", err)
	}
}

func TestImageDownloadResume(t *testing.T) {
	payload := []byte("abcdefghijklmnopqrstuvwxyz012345")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var ranges []string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload[:10])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("hijack unsupported")
				return
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		}
		serveRange(w, r, payload)
	}))
	defer origin.Close()

	srv, filename := fixtureController(t, payload, digest, origin.URL)
	if err := srv.ensureControllerImage(context.Background(), filename); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(srv.applianceDir, filename))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("resumed image %q", got)
	}
	if len(ranges) < 2 || ranges[1] == "" {
		t.Fatalf("expected a resumed range request, got %v", ranges)
	}
}

func fixtureController(t *testing.T, payload []byte, digest, origin string) (*Server, string) {
	t.Helper()
	filename := "fixture-debian13-arm64.tar.gz"
	dir := t.TempDir()
	appDir := filepath.Join(dir, "appliances")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`apiVersion: droidve/v1
kind: Appliance
metadata:
  name: fixture
  displayName: Fixture
  version: "1"
runtime:
  adapter: linux-pocketlinux
  arch: arm64
image:
  url: "controller:///api/v1/images/%s"
  local: "%s"
  download: "https://example.invalid/%s"
  sha256: "%s"
  size: %d
start:
  command: ["/bin/sh"]
`, filename, filename, filename, digest, len(payload))
	if err := os.WriteFile(filepath.Join(appDir, "fixture.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, filename)
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	signed, err := imagestore.Sign(key, "Service", filename, src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}

	srv := newDownloadTestServer(t, appDir, dir, origin)
	srv.imageTrust = []imagestore.Image{signed}
	srv.imagePub = pub
	return srv, filename
}

func newDownloadTestServer(t *testing.T, appDir, dataDir, origin string) *Server {
	t.Helper()
	if dataDir == "" {
		dataDir = t.TempDir()
	}
	if appDir == "" {
		appDir = filepath.Join(dataDir, "appliances")
		_ = os.MkdirAll(appDir, 0o755)
	}
	srv, err := New(Config{
		DataDir:       dataDir,
		AdminPassword: "test-password",
		PlainHTTP:     true,
		DiscoveryPort: 0,
		ApplianceDir:  appDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		srv.imageURLOverride = func(filename, original string) string {
			return strings.TrimRight(origin, "/") + "/" + filename
		}
		srv.imageClient = &http.Client{Timeout: 0}
	}
	return srv
}

func serveRange(w http.ResponseWriter, r *http.Request, payload []byte) {
	start := 0
	if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
		part := strings.TrimPrefix(rng, "bytes=")
		part = strings.TrimSuffix(part, "-")
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > len(payload) {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start = n
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
	}
	_, _ = io.WriteString(w, string(payload[start:]))
}
