package runtime

import (
	"bytes"
	"crypto/sha256"
	"os"
	"testing"
)

func TestPiHoleWorkerInstall(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.Mkdir("opt", 0700); err != nil {
		t.Fatal(err)
	}
	if err = installPiHole(r); err != nil {
		t.Fatal(err)
	}
	const f = "opt/droidve-pihole/pihole-FTL"
	b, err := r.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 42 || !bytes.HasPrefix(b, []byte("\x7fELF")) || b[18] != 183 || b[19] != 0 {
		t.Fatal("expected ARM64 ELF")
	}
	hash := sha256.Sum256(b[:len(b)-32])
	if !bytes.Equal(hash[:], b[len(b)-32:]) || string(b[len(b)-41:len(b)-32]) != "sha256sum" {
		t.Fatal("invalid FTL trailer")
	}
	if st, e := r.Stat(f); e != nil || st.Mode().Perm()&0100 == 0 {
		t.Fatal("not executable")
	}
	if installPiHole(r) == nil {
		t.Fatal("replaced existing runtime")
	}
}
