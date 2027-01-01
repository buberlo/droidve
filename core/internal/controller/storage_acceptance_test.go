package controller

import (
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

// Exercises the common block adapter with file-backed stand-ins and a memory
// LUN. No USB hardware, external network or real filesystem export is used.
func TestSimulatedStorageTransfer(t *testing.T) {
	for _, label := range []string{"USB", "SMB", "NFS", "iSCSI"} {
		t.Run(label, func(t *testing.T) {
			const size = 100 << 20
			var medium shareFile
			if label == "iSCSI" {
				medium = &lunDevice{client: &testLUN{data: make([]byte, size+4096)}, lun: 3}
			} else {
				f, e := os.CreateTemp(t.TempDir(), "simulated-disk")
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				medium = f
			}
			disk := &shareDisk{medium, size, func() error { return nil }, func() {}}
			src, dst := sha256.New(), sha256.New()
			buf := make([]byte, 128<<10)
			for off := 0; off < size; off += len(buf) {
				for i := range buf {
					buf[i] = byte(i + off/len(buf))
				}
				src.Write(buf)
				if n, e := disk.WriteAt(buf, int64(off)); n != len(buf) || e != nil {
					t.Fatal(off, n, e)
				}
			}
			for off := 0; off < size; off += len(buf) {
				clear(buf)
				if n, e := disk.ReadAt(buf, int64(off)); n != len(buf) || e != nil {
					t.Fatal(off, n, e)
				}
				dst.Write(buf)
			}
			if string(src.Sum(nil)) != string(dst.Sum(nil)) {
				t.Fatal("data mismatch")
			}
			t.Log(fmt.Sprintf("simulated %s 100 MiB SHA-256 %x", label, dst.Sum(nil)))
		})
	}
}
