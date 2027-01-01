//go:build linux || darwin

package runtime

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCLRBackup(t *testing.T) {
	dir := t.TempDir()
	const prefix = "rootfs/tmp/clr-debug-pipe-25589-7629215-"
	if err := os.MkdirAll(filepath.Join(dir, "rootfs/tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, prefix+"in"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, prefix+"out"), []byte("persistent"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "snap.gz")
	if _, _, err := CreateSnapshotArchive(dir, []string{"rootfs"}, archive); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if h.Typeflag == tar.TypeFifo {
			t.Fatal("archived transient pipe")
		}
	}
	dst := t.TempDir()
	if err = unpackBackup(archive, dst, 1<<20); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dst, prefix+"out")); err != nil || string(data) != "persistent" {
		t.Fatal("lost regular file")
	}
}

func TestLegacyCLRPipe(t *testing.T) {
	for _, name := range []string{"rootfs/tmp/clr-debug-pipe-1-2-in", "rootfs/tmp/clr-debug-pipe-1-2-out", "rootfs/tmp/other", "data/clr-debug-pipe-1-2-in", "rootfs/tmp/clr-debug-pipe-1-X-out"} {
		f, err := os.CreateTemp(t.TempDir(), "old")
		if err != nil {
			t.Fatal(err)
		}
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		if err = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeFifo}); err != nil {
			t.Fatal(err)
		}
		for _, c := range []io.Closer{tw, gz, f} {
			if err = c.Close(); err != nil {
				t.Fatal(err)
			}
		}
		dst := t.TempDir()
		err = unpackBackup(f.Name(), dst, 1<<20)
		valid := name == "rootfs/tmp/clr-debug-pipe-1-2-in" || name == "rootfs/tmp/clr-debug-pipe-1-2-out"
		if (err == nil) != valid {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err = os.Lstat(filepath.Join(dst, name)); !os.IsNotExist(err) {
			t.Fatal("created pipe")
		}
	}
}
