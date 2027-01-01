package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateFailureRestoresOriginal(t *testing.T) {
	dir, stage := t.TempDir(), t.TempDir()
	for _, name := range restoreEntries {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		if name != "config.json" {
			os.WriteFile(filepath.Join(stage, name), []byte("trial"), 0600)
		}
	}
	if installTree(dir, stage) == nil {
		t.Fatal("incomplete staging accepted")
	}
	for _, name := range restoreEntries {
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil || string(b) != "original" {
			t.Fatal("rollback lost", name)
		}
	}
}
