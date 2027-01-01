package serverbackup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSparseDiskBounds(t *testing.T) {
	for _, test := range []struct {
		name                string
		size, budget, holes int64
		success             bool
	}{
		{"unaligned tail", 262149, 65536, holeAllowance, true},
		{"short input", 262150, 65536, holeAllowance, false},
		{"exhausted budget", 262149, 65535, holeAllowance, false},
		{"exhausted allowance", 262149, 65536, 0, false},
		{"maximum exceeded", 257 << 30, 65536, holeAllowance, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := make([]byte, 262149)
			data[65537] = 41
			dst, err := os.Create(filepath.Join(t.TempDir(), "disk.raw"))
			if err != nil {
				t.Fatal(err)
			}
			defer dst.Close()
			n, err := restoreDisk(dst, bytes.NewReader(data), test.size, &test.budget, &test.holes)
			if (err == nil) != test.success {
				t.Fatal(n, err)
			}
			if test.success {
				got, err := os.ReadFile(dst.Name())
				if err != nil || !bytes.Equal(got, data) || test.budget != 0 || n != test.size {
					t.Fatal("sparse mismatch")
				}
			}
		})
	}
	for _, name := range []string{"files/controller/vms/media/disk.raw", "files/controller/vms/0000000000000000/disk.raw.old", "files/agent/disk.raw"} {
		if vmDisk.MatchString(name) {
			t.Fatal("unexpected sparse exception", name)
		}
	}
}
