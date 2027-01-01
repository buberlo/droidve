package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestBooksRejectsCorruptPackageBeforeExtraction(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "opt"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "bad.apk")
	if err := os.WriteFile(file, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := &PocketLinuxAdapter{}
	a.cfg.ImageFetcher = func(_ context.Context, url, digest, arch string) (string, error) {
		if !strings.HasPrefix(url, booksMirror) || len(digest) != 64 || arch != "arm64" {
			t.Fatal("unverified package request")
		}
		return file, nil
	}
	err = a.installBooksNode(context.Background(), protocol.InstanceSpec{}, dir, root)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum error: %v", err)
	}
	for _, name := range []string{"opt/books-apks", "opt/books-node"} {
		if _, err = root.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("unexpected install residue %s: %v", name, err)
		}
	}
}

func TestBooksProgressWithoutLayerFile(t *testing.T) {
	mi := &managedInstance{status: protocol.StateCreating}
	mi.trackLayer(nil, protocol.InstallProgress{Package: "nodejs.apk", Layer: 11, Layers: 11})
	p := mi.installation()
	mi.trackLayer(nil, protocol.InstallProgress{Package: "Alpine Node 24", Unpacking: true})
	if p == nil || p.Package != "nodejs.apk" || p.Layer != 11 || !mi.installation().Unpacking {
		t.Fatal("package progress missing or overwritten")
	}
	mi.trackLayer(nil, protocol.InstallProgress{})
	if mi.installation() != nil {
		t.Fatal("stale package progress")
	}
}
