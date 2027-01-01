package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"github.com/buberlo/droidve/internal/protocol"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupSkipsStaleSocket(t *testing.T) {
	dir, e := os.MkdirTemp("", "sock")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "service.sock"), Net: "unix"})
	if e != nil {
		t.Fatal(e)
	}
	l.SetUnlinkOnClose(false)
	l.Close()
	if e = os.WriteFile(filepath.Join(dir, "data"), []byte("sample"), 0600); e != nil {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if e = writeGuestTree(tw, dir, []string{"service.sock", "data"}); e != nil {
		t.Fatal(e)
	}
	if e = tw.Close(); e != nil {
		t.Fatal(e)
	}
	tr := tar.NewReader(&buf)
	h, e := tr.Next()
	if e != nil || h.Name != "data" {
		t.Fatal("missing data", e)
	}
	if _, e = tr.Next(); e != io.EOF {
		t.Fatal("unexpected archive entry")
	}
}

// Exercise limits with a sparse file and an intentionally header-only archive.
// Never allocate a full 16 GiB payload on the tablet.
func TestBackupSizeBoundaries(t *testing.T) {
	dir := t.TempDir()
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: dir, RuntimeBin: "/unused"})
	if e != nil {
		t.Fatal(e)
	}
	transfer := strings.Repeat("c", 32)
	p := protocol.BackupChunk{Transfer: transfer, Offset: (8 << 30) - 1, Data: []byte{1}}
	name := filepath.Join(dir, ".import-"+transfer)
	if err := os.WriteFile(name, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(name, p.Offset); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Backup("backup_write", p); err != nil {
		t.Fatal(err)
	}
	p.Offset++
	if _, err := a.Backup("backup_write", p); err == nil {
		t.Fatal("over 8 GiB accepted")
	}
	if st, err := os.Stat(name); err != nil || st.Size() != 8<<30 {
		t.Fatal("unexpected archive size")
	}
	for i := int64(0); i <= 1; i++ {
		f, e := os.Create(filepath.Join(dir, "header.gz"))
		if e != nil {
			t.Fatal(e)
		}
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		if e = tw.WriteHeader(&tar.Header{Name: "rootfs", Mode: 0600, Size: (16 << 30) - 512 + i}); e != nil {
			t.Fatal(e)
		}
		if e = gz.Close(); e != nil {
			t.Fatal(e)
		}
		f.Close()
		dst := t.TempDir()
		e = unpackBackup(f.Name(), dst, 16<<30)
		if i == 0 && !errors.Is(e, io.ErrUnexpectedEOF) {
			t.Fatalf("expected a truncated payload at the exact limit, got %v", e)
		}
		if i == 1 && (e == nil || !strings.Contains(e.Error(), "insufficient space")) {
			t.Fatalf("size guard: %v", e)
		}
	}
}
