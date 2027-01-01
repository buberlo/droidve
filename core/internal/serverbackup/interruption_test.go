package serverbackup

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

type interruptedProvider struct {
	t      *testing.T
	dir    string
	staged bool
}

func (r *interruptedProvider) Read([]byte) (int, error) {
	r.t.Helper()
	paths, err := filepath.Glob(filepath.Join(r.dir, ".restore-host-*", "files", "agent", "instances", "vm-test", "data", "sample"))
	if err != nil || len(paths) != 1 {
		r.t.Fatal("stream stopped before guest extraction", err)
	}
	info, err := os.Stat(paths[0])
	if err != nil || info.Size() == 0 {
		r.t.Fatal("no guest data written before interruption", err)
	}
	r.staged = true
	return 0, errors.New("test provider disconnected")
}

func TestInterruptedProviderRetry(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	sample := make([]byte, 512<<10)
	if _, err := rand.Read(sample); err != nil {
		t.Fatal(err)
	}
	guest := "files/agent/instances/vm-test/data/sample"
	for name, data := range map[string][]byte{guest: sample, "files/controller/state.json": []byte("{}")} {
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	if err := ExportTo(source, &archive, "interruption", Settings{Password: "offline fixture password", Recipient: pub, SourceConfirmed: true}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "target")
	settings := Settings{Password: secret, Kit: true, SourceConfirmed: true}
	provider := &interruptedProvider{t: t, dir: dir}
	broken := io.MultiReader(bytes.NewReader(archive.Bytes()[:archive.Len()*3/4]), provider)
	if _, err := RestoreFrom(broken, dest, settings, 4<<20); err == nil || !provider.staged {
		t.Fatal("interruption not exercised", err)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal("published partial guest")
	}
	if paths, err := filepath.Glob(filepath.Join(dir, ".restore-host-*")); err != nil || len(paths) != 0 {
		t.Fatal("stale staging directory", err)
	}
	if _, err := RestoreFrom(bytes.NewReader(archive.Bytes()), dest, settings, 4<<20); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{source, dest} {
		got, err := os.ReadFile(filepath.Join(root, guest))
		if err != nil || !bytes.Equal(sample, got) {
			t.Fatal("guest mismatch", err)
		}
	}
}
