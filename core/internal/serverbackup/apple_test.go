//go:build darwin || linux

package serverbackup

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

func TestApplePipeRecovery(t *testing.T) {
	home := t.TempDir()
	const inbox = "root/private/var/mobile/Media/iDroidInbox/.wake"
	const clip = "root/private/var/mobile/Containers/Data/Application/fixture/Library/Caches/idroid-clip-"
	file := func(rel string) string {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := os.WriteFile(file("files/controller/state.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	pipes := []string{"quick-actions.fifo", "pad/quick-actions.fifo", "tv/quick-actions.fifo", inbox, clip + "in", clip + "out"}
	for _, name := range pipes {
		if err := syscall.Mkfifo(file("files/apple/"+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	regular := "files/apple/mac/quick-actions.fifo"
	if err := os.WriteFile(file(regular), []byte("persistent"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"root", "tv/root", "pad/root", "mac/root", "watch/root"} {
		if err := os.Symlink("private/var", file("files/apple/"+dir+"/var")); err != nil {
			t.Fatal(err)
		}
	}
	pub, _, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{Password: "offline fixture passphrase", Recipient: pub}
	archive := filepath.Join(t.TempDir(), "host.dve")
	if err = Export(home, archive, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	inv, err := Restore(archive, dest, cfg, 4<<20)
	if err != nil || inv.Files != 2 {
		t.Fatal("restore", err, inv.Files)
	}
	for _, name := range pipes {
		if _, err = os.Lstat(filepath.Join(dest, "files/apple", name)); !os.IsNotExist(err) {
			t.Fatal("restored a transient pipe")
		}
	}
	if b, err := os.ReadFile(filepath.Join(dest, regular)); err != nil || string(b) != "persistent" {
		t.Fatal("lost regular file")
	}
	for _, dir := range []string{"root", "tv/root", "pad/root", "mac/root", "watch/root"} {
		if target, err := os.Readlink(filepath.Join(dest, "files/apple", dir, "var")); err != nil || target != "private/var" {
			t.Fatal("missing guest link")
		}
	}
	t.Log("Six transient pipes omitted. Regular file and five guest links preserved.")
	if err = syscall.Mkfifo(file("files/apple/root/unknown.fifo"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Export(home, archive+".bad", "fixture", cfg); err == nil {
		t.Fatal("unknown pipe silently dropped")
	}
	if _, err = os.Stat(archive + ".bad"); !os.IsNotExist(err) {
		t.Fatal("partial archive left behind")
	}
	t.Log("Unknown pipe blocked export. No partial archive retained.")
}
