package serverbackup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

func TestSmallFileBudget(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "source")
	dir := filepath.Join(src, "files/controller")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 64; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.Join(dir, "state.json")
	if err := os.WriteFile(state, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	pub, _, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{Password: "offline test password", Recipient: pub, SourceConfirmed: true}
	archive := filepath.Join(base, "backup")
	if err := Export(src, archive, "test", cfg); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(base, "restore")
	if _, err := Restore(archive, dest, cfg, 128<<10); err == nil || !strings.Contains(err.Error(), "insufficient restore budget") {
		t.Fatalf("expected budget refusal, got %v", err)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal("partial restore published")
	}
	if paths, err := filepath.Glob(filepath.Join(base, ".restore-host-*")); err != nil || len(paths) != 0 {
		t.Fatal("staging data left behind")
	}
	if _, err := Restore(archive, dest, cfg, 1<<20); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{src, dest} {
		for i := 0; i < 64; i++ {
			b, err := os.ReadFile(filepath.Join(root, "files/controller", fmt.Sprint(i)))
			if err != nil || string(b) != "x" {
				t.Fatal("changed file", i, err)
			}
		}
	}
}

func TestPartialDiskBlockBudget(t *testing.T) {
	for _, amount := range []int64{4095, 4096} {
		f, err := os.CreateTemp(t.TempDir(), "disk")
		if err != nil {
			t.Fatal(err)
		}
		holes, budget := int64(holeAllowance), amount
		_, err = restoreDisk(f, strings.NewReader("x"), 1, &budget, &holes)
		f.Close()
		if amount == 4095 && (err == nil || budget != amount) || amount == 4096 && (err != nil || budget != 0) {
			t.Fatal(amount, budget, err)
		}
	}
}
