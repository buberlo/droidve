package runtime

import (
	"context"
	"github.com/buberlo/droidve/internal/vault"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestBackupRestoreCopy(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	g, e := a.Create(ctx, protocol.InstanceSpec{Name: "original", Appliance: "gitea", Ports: []protocol.PortMapping{{Name: "http", Guest: 13001}}, AutoStart: true})
	if e != nil {
		t.Fatal(e)
	}
	conf := "var/lib/gitea/custom/conf/app.ini"
	file := filepath.Join(g.RootfsPath, conf)
	if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("[server]\nHTTP_PORT = 13001\n"), 0600); e != nil {
		t.Fatal(e)
	}
	snap, e := a.Snapshot(ctx, g.ID, "drill", "")
	if e != nil {
		t.Fatal(e)
	}
	p := protocol.BackupChunk{Instance: g.ID, Snapshot: snap.ID, Name: "copy", Port: 13002, Transfer: strings.Repeat("3", 32), Digest: snap.SHA256}
	data, e := a.Backup("backup_read", p)
	if e != nil {
		t.Fatal(e)
	}
	p.Data = data.([]byte)
	commit := func(p protocol.BackupChunk) (any, error) {
		if _, e = a.Backup("backup_write", p); e != nil {
			t.Fatal(e)
		}
		return a.Backup("backup_commit", p)
	}
	bad := p
	bad.Digest = "broken"
	if _, e = commit(bad); e == nil {
		t.Fatal("corrupt backup accepted")
	}
	bad = p
	bad.Port = 13001
	if _, e = commit(bad); e == nil {
		t.Fatal("occupied port accepted")
	}
	if len(a.List()) != 1 {
		t.Fatal("failed restore published a guest")
	}
	obj, e := commit(p)
	if e != nil {
		t.Fatal(e)
	}
	restored := obj.(protocol.InstanceInfo)
	if restored.Status != protocol.StateStopped || restored.ID == g.ID || restored.Ports[0].Guest != 13002 {
		t.Fatal(restored)
	}
	for path, port := range map[string]string{file: "13001", filepath.Join(restored.RootfsPath, conf): "13002"} {
		b, e := os.ReadFile(path)
		if e != nil || !strings.Contains(string(b), port) {
			t.Fatal(path, e)
		}
	}
	if _, e = commit(p); e == nil {
		t.Fatal("duplicate guest accepted")
	}
}

func TestRestoreInferencePort(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	g, e := a.Create(ctx, protocol.InstanceSpec{Name: "inference", Appliance: "llama-cpp", Command: []string{"/opt/llama.cpp/start-llama.sh"}, Env: map[string]string{"LLAMA_PORT": "18001"}, Ports: []protocol.PortMapping{{Name: "http", Guest: 18001, LAN: 8080}}})
	if e != nil {
		t.Fatal(e)
	}
	snap, e := a.Snapshot(ctx, g.ID, "model", "")
	if e != nil {
		t.Fatal(e)
	}
	req := protocol.BackupChunk{Instance: g.ID, Snapshot: snap.ID, Name: "inference-copy", Port: 18002, Transfer: strings.Repeat("4", 32), Digest: snap.SHA256}
	data, e := a.Backup("backup_read", req)
	if e != nil {
		t.Fatal(e)
	}
	req.Data = data.([]byte)
	if _, e = a.Backup("backup_write", req); e != nil {
		t.Fatal(e)
	}
	obj, e := a.Backup("backup_commit", req)
	if e != nil {
		t.Fatal(e)
	}
	copy := obj.(protocol.InstanceInfo)
	managed, ok := a.getManaged(copy.ID)
	if !ok || managed.spec.Env["LLAMA_PORT"] != "18002" || copy.Ports[0].Guest != 18002 || copy.Ports[0].LAN != 0 {
		t.Fatal("restore did not isolate the model endpoint")
	}
}

func TestBusyGuestCannotBeArchivedOrDeleted(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	g, e := a.Create(ctx, protocol.InstanceSpec{Name: "busy", Command: []string{"/bin/sh"}})
	if e != nil {
		t.Fatal(e)
	}
	mi, _ := a.getManaged(g.ID)
	for _, state := range []protocol.InstanceState{protocol.StateStarting, protocol.StateStopping} {
		mi.status = state
		if _, e = a.Snapshot(ctx, g.ID, "busy", ""); e == nil {
			t.Fatal("snapshot of transitioning guest")
		}
		if e = a.Delete(ctx, g.ID); e == nil {
			t.Fatal("removed transitioning guest")
		}
		if _, ok := a.Get(g.ID); !ok {
			t.Fatal("lost guest")
		}
	}
	mi.status = protocol.StateStopped
	mi.archiving = true
	if _, e = a.Start(ctx, g.ID); e == nil {
		t.Fatal("started during archive")
	}
}

func TestTrialRestoreAndScheduledAudit(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	g, e := a.Create(ctx, protocol.InstanceSpec{Name: "sample", Command: []string{"/bin/sh"}})
	if e != nil {
		t.Fatal(e)
	}
	pub, secret, e := vault.Kit()
	if e != nil {
		t.Fatal(e)
	}
	p := protocol.RecoveryRequest{Instance: g.ID, Action: "init", Password: "a test recovery password", Keep: 2, Recipient: pub}
	if _, e = a.Recovery(ctx, p); e != nil {
		t.Fatal(e)
	}
	p.Action = "capture"
	if _, e = a.Recovery(ctx, p); e != nil {
		t.Fatal(e)
	}
	repo := filepath.Join(a.cfg.DataDir, "recovery", g.ID)
	r, e := vault.Open(repo)
	if e != nil {
		t.Fatal(e)
	}
	p.At = r.Points[0].At.Format(time.RFC3339Nano)
	p.Action = "verify"
	p.Kit = true
	p.Password = secret
	if _, e = a.Recovery(ctx, p); e != nil {
		t.Fatal(e)
	}
	if matches, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, ".trial-*")); len(matches) > 0 || len(a.List()) != 1 {
		t.Fatal("trial left a guest")
	}
	if e = os.Remove(filepath.Join(repo, r.Points[0].Blocks[0].Stored)); e != nil {
		t.Fatal(e)
	}
	p.Action = "scheduled"
	if _, e = a.Recovery(ctx, p); e != nil {
		t.Fatal(e)
	}
	r, e = vault.Open(repo)
	if e != nil || r.AuditError == "" || r.LastTrial.IsZero() {
		t.Fatal("missing audit evidence")
	}
	p.Action = "verify"
	if _, e = a.Recovery(ctx, p); e == nil {
		t.Fatal("verified damaged data")
	}
}
