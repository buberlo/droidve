package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestModelRestore(t *testing.T) {
	ctx := context.Background()
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if err != nil {
		t.Fatal(err)
	}
	create := func(app string, port int) protocol.InstanceInfo {
		g, e := a.Create(ctx, protocol.InstanceSpec{Name: app, Appliance: app, Command: []string{"/bin/sh"}, Ports: []protocol.PortMapping{{Name: "http", Guest: port}}})
		if e != nil {
			t.Fatal(e)
		}
		return g
	}
	model := create("llama-cpp", 18123)
	ui := create("open-webui", 13227)
	script, err := protocol.ServicePackages["open-webui"].Launcher()
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.Replace(script, []byte("${DVE_MODEL_PORT:-18001}"), []byte("18001"), 1)
	if bytes.Equal(old, script) {
		t.Fatal("missing configurable endpoint")
	}
	file := filepath.Join(ui.RootfsPath, "opt/droidve-launch")
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, old, 0700); err != nil {
		t.Fatal(err)
	}
	snap, err := a.Snapshot(ctx, ui.ID, "original", "")
	if err != nil {
		t.Fatal(err)
	}
	mi, _ := a.getManaged(ui.ID)
	archive := filepath.Join(mi.snapsDir, snap.ID+".tar.gz")
	req := protocol.BackupChunk{Name: "web-copy", Port: 14227, ModelID: ui.ID}
	if _, err = a.restoreCopy(archive, req); err == nil {
		t.Fatal("accepted incorrect service type")
	}
	req.ModelID = model.ID
	copy, err := a.restoreCopy(archive, req)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Env["DVE_MODEL_PORT"] != "18123" || copy.Env["DVE_HTTP_PORT"] != "14227" {
		t.Fatal("incorrect endpoints")
	}
	if b, e := os.ReadFile(filepath.Join(copy.RootfsPath, "opt/droidve-launch")); e != nil || !bytes.Equal(b, script) {
		t.Fatal("wrong launcher")
	}
	if b, e := os.ReadFile(file); e != nil || !bytes.Equal(b, old) {
		t.Fatal("changed original")
	}
	if _, err = a.Start(ctx, copy.ID); err == nil {
		t.Fatal("started without selected model")
	}
	t.Log("Launcher and local port remapped. Original unchanged. Stopped model rejected.")
	if err = os.WriteFile(file, []byte("#!/bin/sh\necho custom\n"), 0700); err != nil {
		t.Fatal(err)
	}
	snap, err = a.Snapshot(ctx, ui.ID, "custom", "")
	if err != nil {
		t.Fatal(err)
	}
	req.Name = "other-copy"
	req.Port++
	if _, err = a.restoreCopy(filepath.Join(mi.snapsDir, snap.ID+".tar.gz"), req); err == nil {
		t.Fatal("replaced a custom launcher")
	}
	t.Log("Custom launcher preserved")
}
