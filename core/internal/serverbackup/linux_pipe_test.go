//go:build darwin || linux

package serverbackup

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

func TestLinuxPipeRecovery(t *testing.T) {
	home := t.TempDir()
	const guest = "files/agent/instances/vm-test/rootfs/"
	const pipe = guest + "tmp/clr-debug-pipe-25589-7629215-"
	for _, dir := range []string{"files/controller", guest + "tmp", guest + "srv/files"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"files/controller/state.json": "{}", guest + "srv/files/media": "sample", pipe + "out": "regular"}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(home, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(home, pipe+"in"), 0600); err != nil {
		t.Fatal(err)
	}
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{SourceConfirmed: true, Password: "fixture only backup passphrase", Recipient: pub}
	archive := filepath.Join(t.TempDir(), "host.dve")
	if err = Export(home, archive, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Settings{cfg, {Kit: true, Password: secret}} {
		dest := filepath.Join(t.TempDir(), "restored")
		inv, err := Restore(archive, dest, mode, 4<<20)
		if err != nil || inv.Files != len(files) {
			t.Fatal(err, inv.Files)
		}
		for name, data := range files {
			if name == "files/controller/state.json" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dest, name))
			if err != nil || string(b) != data {
				t.Fatal(name, err)
			}
		}
		if _, err = os.Lstat(filepath.Join(dest, pipe+"in")); !os.IsNotExist(err) {
			t.Fatal("restored diagnostic pipe")
		}
		t.Log("Media and regular file retained, transient pipe omitted. Planned transfer:", mode.SourceConfirmed)
	}
	for _, name := range []string{guest + "srv/files/clr-debug-pipe-1-2-in", guest + "tmp/unknown.fifo", "files/controller/clr-debug-pipe-1-2-in"} {
		p := filepath.Join(home, name)
		if err = syscall.Mkfifo(p, 0600); err != nil {
			t.Fatal(err)
		}
		if err = Export(home, archive+".bad", "fixture", cfg); err == nil {
			t.Fatal("accepted unexpected pipe", name)
		}
		if _, err = os.Stat(archive + ".bad"); !os.IsNotExist(err) {
			t.Fatal("retained incomplete archive")
		}
		if err = os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("Three unrelated FIFOs rejected. No partial export retained.")
}
