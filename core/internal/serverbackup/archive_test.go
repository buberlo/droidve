package serverbackup

import (
	"encoding/json"
	"github.com/buberlo/droidve/internal/store"
	"github.com/buberlo/droidve/internal/vault"
	"os"
	"path/filepath"
	"testing"
)

func TestHostRecovery(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "source")
	for name, data := range map[string]string{
		"files/controller/state.json":               `{"cluster_name":"test","sessions":{"old":{"username":"demo"}},"api_tokens":{"access":{"name":"existing"}},"pairing_tickets":{"ticket":{}}}`,
		"files/agent/cache/layers/partial.blob":     "unfinished",
		"files/agent/instances/vm-test/data/sample": "saved", "files/controller/certs/key": "test", "shared_prefs/droidve_prefs.xml": "test", "files/agent/agent_state.json": "{}",
	} {
		path := filepath.Join(src, name)
		os.MkdirAll(filepath.Dir(path), 0700)
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	pub, secret, e := vault.Kit()
	if e != nil {
		t.Fatal(e)
	}
	cfg := Settings{Password: "offline test password", Recipient: pub, SourceConfirmed: true}
	backup := filepath.Join(base, "host.dve")
	if e = Export(src, backup, "test", cfg); e != nil {
		t.Fatal(e)
	}
	if _, e = Restore(backup, src, cfg, 1<<20); e == nil {
		t.Fatal("overwrote source")
	}
	for _, mode := range []string{"handover", "loss"} {
		dest := filepath.Join(base, mode)
		if mode == "loss" {
			cfg = Settings{Password: secret, Kit: true}
		}
		inv, e := Restore(backup, dest, cfg, 1<<20)
		if e != nil || inv.Files != 5 {
			t.Fatal(e)
		}
		if _, err := os.Lstat(filepath.Join(dest, "files/agent/cache/layers/partial.blob")); !os.IsNotExist(err) {
			t.Fatal("restored a temporary package layer")
		}
		b, e := os.ReadFile(filepath.Join(dest, "files/agent/instances/vm-test/data/sample"))
		if e != nil || string(b) != "saved" {
			t.Fatal("data missing")
		}
		b, _ = os.ReadFile(filepath.Join(dest, "files/controller/state.json"))
		var s store.State
		if json.Unmarshal(b, &s) != nil || len(s.PairingTickets) != 0 || (len(s.Sessions) == 1) != (mode == "handover") || (len(s.APITokens) == 1) != (mode == "handover") {
			t.Fatal("access policy failed")
		}
		if _, e = os.Stat(filepath.Join(dest, "files/controller/certs/key")); (e == nil) != (mode == "handover") {
			t.Fatal("TLS identity")
		}
	}
	if _, e = Restore(backup, filepath.Join(base, "small"), cfg, 1); e == nil {
		t.Fatal("space budget ignored")
	}
}

func TestGuestLinks(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{"files/controller/vms/one", "files/apple/root", "files/agent/instances/one/rootfs", "cache"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "files/controller/state.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	vm := "files/controller/vms/one/qemu"
	apple := "files/apple/root/logs"
	linux := "files/agent/instances/one/rootfs/bin"
	for name, dest := range map[string]string{vm: "/data/app/name/lib/arm64/libvm_qemu.so", apple: "private/logs", linux: "usr/bin"} {
		if err := os.Symlink(dest, filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	pub, _, _ := vault.Kit()
	cfg := Settings{Password: "offline test password", Recipient: pub, SourceConfirmed: true}
	path := filepath.Join(home, "cache/archive")
	if err := Export(home, path, "test", cfg); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "copy")
	if _, err := Restore(path, dest, cfg, 1<<20); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{apple, linux} {
		if _, err := os.Readlink(filepath.Join(dest, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dest, vm)); !os.IsNotExist(err) {
		t.Fatal("stale APK link")
	}
}

func TestExternalFolderRecovery(t *testing.T) {
	home := t.TempDir()
	disk := t.TempDir()
	os.MkdirAll(filepath.Join(home, "files/controller"), 0700)
	os.WriteFile(filepath.Join(home, "files/controller/state.json"), []byte("{}"), 0600)
	os.MkdirAll(filepath.Join(disk, "photos/demo"), 0700)
	os.WriteFile(filepath.Join(disk, "photos/demo/test"), []byte("sample"), 0600)
	os.WriteFile(filepath.Join(disk, "private"), []byte("excluded"), 0600)
	pub, _, _ := vault.Kit()
	c := Settings{Password: "offline test password", Recipient: pub, SourceConfirmed: true, Mounts: map[string]string{"USB-1": disk}, Folders: []FolderRule{{"USB-1", "photos/demo"}}}
	archive := filepath.Join(t.TempDir(), "encrypted")
	if e := Export(home, archive, "test", c); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(t.TempDir(), "copy")
	inv, e := Restore(archive, dest, c, 1<<20)
	if e != nil || len(inv.Folders) != 1 || inv.Files != 2 {
		t.Fatal(inv, e)
	}
	matches, _ := filepath.Glob(filepath.Join(dest, "files/recovered-drives-*/USB-1/photos/demo/test"))
	if len(matches) != 1 {
		t.Fatal("missing recovered folder")
	}
	b, e := os.ReadFile(matches[0])
	if e != nil || string(b) != "sample" {
		t.Fatal(e)
	}
	if e = os.Symlink("../private", filepath.Join(disk, "photos/link")); e != nil {
		t.Fatal(e)
	}
	for _, value := range []string{"photos", "../private", "missing"} {
		c.Folders[0].Folder = value
		if Export(home, archive+"-bad", "test", c) == nil {
			t.Fatal("unsafe or missing source", value)
		}
	}
}
