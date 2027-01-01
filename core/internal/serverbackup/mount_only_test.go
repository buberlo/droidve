package serverbackup

import (
	"archive/tar"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

func TestMountOnly(t *testing.T) {
	home, drive, other := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(root, name, data string) {
		f := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(home, "files/controller/state.json", "{}")
	write(drive, "Photos/sample", "photo")
	write(drive, "Movies/clip", "do not include")
	write(drive, "Movies2/sample", "similar name")
	write(other, "Movies/sample", "different volume")
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{Password: "disposable test password", Recipient: pub, Mounts: map[string]string{"USB-A": drive, "USB-B": other},
		Folders: []FolderRule{{"USB-A", "."}, {"USB-B", "Movies"}}, MountOnly: []FolderRule{{"USB-A", "Movies"}}}
	archive := filepath.Join(t.TempDir(), "copy.dve")
	if err = Export(home, archive, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(drive, drive+"-offline"); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(drive+"-offline", drive)
	dest := filepath.Join(t.TempDir(), "restore")
	inv, err := Restore(archive, dest, Settings{Password: secret, Kit: true}, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.MountOnly) != 1 || inv.MountOnly[0] != cfg.MountOnly[0] {
		t.Fatal("missing rule")
	}
	base := filepath.Join(dest, "files")
	records, _ := filepath.Glob(filepath.Join(base, "recovered-mounts-*.json"))
	if len(records) != 1 {
		t.Fatal("missing mount list")
	}
	data, err := os.ReadFile(records[0])
	var list []FolderRule
	if err != nil || json.Unmarshal(data, &list) != nil || len(list) != 1 || list[0] != cfg.MountOnly[0] {
		t.Fatal("wrong mount list")
	}
	copies, _ := filepath.Glob(filepath.Join(base, "recovered-drives-*"))
	if len(copies) != 1 {
		t.Fatal("missing drive content")
	}
	for file, want := range map[string]string{"USB-A/Photos/sample": "photo", "USB-A/Movies2/sample": "similar name", "USB-B/Movies/sample": "different volume"} {
		if b, e := os.ReadFile(filepath.Join(copies[0], file)); e != nil || string(b) != want {
			t.Fatal(file)
		}
	}
	if _, err = os.Stat(filepath.Join(copies[0], "USB-A/Movies")); !os.IsNotExist(err) {
		t.Fatal("excluded directory recovered")
	}
	t.Log("USB simulation: Photos restored without source, Movies path only, similar name and second drive preserved")
}

func TestMountOnlyValidation(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, "Movies"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink("Movies", filepath.Join(root, "alias")); e != nil {
		t.Fatal(e)
	}
	for _, folder := range []string{"movies", "alias", "../outside", "missing", "Movies", "."} {
		if external(tar.NewWriter(io.Discard), &Inventory{}, []FolderRule{{"USB", "Movies"}}, []FolderRule{{"USB", folder}}, map[string]string{"USB": root}) == nil {
			t.Fatal("unexpected success", folder)
		}
	}
	t.Log("USB simulation: missing, mis-cased, linked, unsafe and conflicting rules rejected")
}
