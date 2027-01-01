package controller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLiveStorageInventory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "drives.json")
	t.Setenv("DROIDVE_STORAGE_FILE", file)
	t.Setenv("DROIDVE_STORAGE", `{"USB-fallback":"/"}`)
	h := vmHost{root: t.TempDir()}
	m := machine{Storage: "USB-example", Disk: 1}
	const id = "0123456789abcdef"
	check := func(available bool) {
		t.Helper()
		_, err := h.diskPath(id, &m, false)
		if (err == nil) != available {
			t.Fatalf("expected available=%v: %v", available, err)
		}
		if _, ok := storageRoots()["USB-fallback"]; ok {
			t.Fatal("used stale storage inventory")
		}
	}
	mount := func(path string) {
		t.Helper()
		data, err := json.Marshal(map[string]string{m.Storage: path})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file+".tmp", data, 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.Rename(file+".tmp", file); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		mount(dir)
		disk := m
		path, err := h.diskPath(id, &disk, true)
		if err != nil {
			t.Fatal(err)
		}
		if dir == a {
			m = disk
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = f.Truncate(1 << 30); err != nil {
			t.Fatal(err)
		}
		f.Close()
		check(dir == a)
	}
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	check(false)
	mount(b)
	marker := filepath.Join(b, ".droidve-volume")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(a, ".droidve-volume"), marker); err != nil {
		t.Fatal(err)
	}
	check(false)
	mount(a)
	check(true)
}

func TestDiskTargetTransitions(t *testing.T) {
	const id = "0000000000000001"
	const usb = "USB-local"
	h := vmHost{root: t.TempDir(), peers: map[string]int{}}
	mounts := map[string]string{}
	vms := map[string]machine{id: {Storage: usb, Disk: 1}}
	root := t.TempDir()
	key, err := volumeKey(root, true)
	if err != nil {
		t.Fatal(err)
	}
	vms[id] = machine{Storage: usb, Disk: 1, Volume: key}
	path := filepath.Join(root, id+".raw")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = file.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	check := func(online, ready bool) {
		t.Helper()
		report, issues := h.storageReport(vms, mounts)
		if report[""].Free == nil || report[""].Capacity == 0 || report[usb].Online != online || (issues[id] == "") != ready {
			t.Fatalf("invalid inventory %+v %v", report, issues)
		}
		if online && (report[usb].Capacity == 0 || report[usb].Free == nil) {
			t.Fatal("missing filesystem capacity")
		}
	}
	check(false, false)
	mounts[usb] = root
	check(true, true)
	mounts[usb] = t.TempDir()
	check(true, false)
	mounts[usb] = root
	if err = file.Truncate(512); err != nil {
		t.Fatal(err)
	}
	check(true, false)
	if err = file.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	check(true, true)
	t.Log("USB fixture: offline, connected, replaced, truncated and reconnected")
	for _, protocol := range []string{"SMB", "NFS", "iSCSI"} {
		label := protocol + "-00000000000000000000000000000001"
		vms[id] = machine{Storage: label, Disk: 8}
		for _, size := range []int{8, 0, 4, 8} {
			if size == 0 {
				delete(h.peers, label)
			} else {
				h.peers[label] = size
			}
			report, issues := h.storageReport(vms, mounts)
			target := report[label]
			if target.Free != nil || target.Online != (size != 0) || (issues[id] == "") != (size == 8) || target.Capacity != uint64(map[int]int{0: 8, 4: 4, 8: 8}[size])<<30 {
				t.Fatal(protocol, size, target, issues)
			}
		}
		t.Log(protocol, "fixture: 8 GiB, offline, size mismatch, reconnected")
	}
}

func TestInternalDiskGuard(t *testing.T) {
	h := vmHost{root: t.TempDir()}
	const id = "0000000000000001"
	m := machine{Disk: 1}
	if err := os.Mkdir(filepath.Join(h.root, id), 0700); err != nil {
		t.Fatal(err)
	}
	path, err := h.diskPath(id, &m, true)
	if err != nil {
		t.Fatal(err)
	}
	check := func(expected bool) {
		t.Helper()
		_, err := h.drive(id, &m)
		_, issues := h.storageReport(map[string]machine{id: m}, nil)
		if (err == nil) != expected || (issues[id] == "") != expected {
			t.Fatal("drive and inventory disagree", err, issues)
		}
	}
	check(false)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	check(false)
	if err = f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err = os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(path+".original", path); err != nil {
		t.Fatal(err)
	}
	check(false)
}
