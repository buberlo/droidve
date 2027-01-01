package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestPocketLinuxLifecycleConsoleSnapshotClone(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	adapter, err := NewPocketLinuxAdapter(PocketLinuxConfig{
		DataDir: dataDir,
		// RuntimeBin empty -> host-exec fallback for unit test
	})
	if err != nil {
		t.Fatalf("NewPocketLinuxAdapter: %v", err)
	}

	inst, err := adapter.Create(ctx, protocol.InstanceSpec{
		ID:      "vm-test1",
		Name:    "shell-test",
		Adapter: AdapterHostExec,
		Command: []string{"/bin/sh"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if inst.Status != protocol.StateStopped {
		t.Fatalf("expected STOPPED, got %s", inst.Status)
	}

	// Put a marker file inside rootfs and data before snapshot
	markerFile := filepath.Join(inst.RootfsPath, "marker.txt")
	if err := os.WriteFile(markerFile, []byte("v1-clean"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	// Start interactive shell on PTY
	inst, err = adapter.Start(ctx, inst.ID)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if inst.Status != protocol.StateRunning || inst.PID <= 0 {
		t.Fatalf("expected RUNNING with pid > 0, got %+v", inst)
	}

	// Attach console, send command, verify output
	con, err := adapter.OpenConsole(ctx, inst.ID, "sess-1", 80, 24)
	if err != nil {
		t.Fatalf("OpenConsole: %v", err)
	}
	defer con.Close()

	if err := con.Write([]byte("echo HELLO_DROIDVE_PTY\n")); err != nil {
		t.Fatalf("console Write: %v", err)
	}

	var got strings.Builder
	deadline := time.After(4 * time.Second)
	for !strings.Contains(got.String(), "HELLO_DROIDVE_PTY") {
		select {
		case chunk := <-con.Output():
			got.Write(chunk)
		case <-deadline:
			t.Fatalf("timed out waiting for PTY output; got so far: %q", got.String())
		}
	}

	// Logs should also contain the output
	logs, err := adapter.Logs(ctx, inst.ID, 50)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	if !strings.Contains(logs, "HELLO_DROIDVE_PTY") {
		t.Fatalf("expected logs to include PTY output, got %q", logs)
	}

	// Snapshot cleanly stops the instance and writes SHA-256 verified tar.gz
	snap, err := adapter.Snapshot(ctx, inst.ID, "baseline", "clean state")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.SHA256) != 64 || snap.SizeBytes <= 0 {
		t.Fatalf("unexpected snapshot metadata: %+v", snap)
	}

	// Mutate marker file, then restore snapshot
	if err := os.WriteFile(markerFile, []byte("v2-mutated"), 0o644); err != nil {
		t.Fatalf("mutate marker: %v", err)
	}
	if _, err := adapter.RestoreSnapshot(ctx, inst.ID, snap.ID); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	restored, err := os.ReadFile(markerFile)
	if err != nil {
		t.Fatalf("read restored marker: %v", err)
	}
	if string(restored) != "v1-clean" {
		t.Fatalf("expected restored marker 'v1-clean', got %q", string(restored))
	}

	// Tamper with snapshot archive and ensure checksum verification rejects restore
	snapTar := filepath.Join(dataDir, "instances", inst.ID, "snapshots", snap.ID+".tar.gz")
	if err := os.WriteFile(snapTar, []byte("corrupted"), 0o644); err != nil {
		t.Fatalf("tamper snap: %v", err)
	}
	if _, err := adapter.RestoreSnapshot(ctx, inst.ID, snap.ID); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got: %v", err)
	}

	// Clone instance
	cloned, err := adapter.Clone(ctx, inst.ID, "shell-clone")
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if cloned.ID == inst.ID || cloned.Name != "shell-clone" {
		t.Fatalf("unexpected clone: %+v", cloned)
	}
	clonedMarker, err := os.ReadFile(filepath.Join(cloned.RootfsPath, "marker.txt"))
	if err != nil || string(clonedMarker) != "v1-clean" {
		t.Fatalf("expected cloned marker 'v1-clean', got %q (err=%v)", string(clonedMarker), err)
	}

	// Delete both
	if err := adapter.Delete(ctx, inst.ID); err != nil {
		t.Fatalf("Delete orig: %v", err)
	}
	if err := adapter.Delete(ctx, cloned.ID); err != nil {
		t.Fatalf("Delete clone: %v", err)
	}
}

func TestPocketLinuxRuntimeBinaryInvocation(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	// Create a mock droidve-runtime script that prints its received argv
	mockBin := filepath.Join(t.TempDir(), "droidve-runtime")
	script := "#!/bin/sh\necho \"MOCK_RUNTIME_ARGS:$*\"\nsleep 2\n"
	if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write mock runtime: %v", err)
	}

	adapter, err := NewPocketLinuxAdapter(PocketLinuxConfig{
		DataDir:    dataDir,
		RuntimeBin: mockBin,
	})
	if err != nil {
		t.Fatalf("NewPocketLinuxAdapter: %v", err)
	}

	inst, err := adapter.Create(ctx, protocol.InstanceSpec{
		ID:      "vm-rt1",
		Name:    "rt-guest",
		Adapter: AdapterPocketLinux,
		Command: []string{"/opt/gitea/gitea", "web"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := adapter.Start(ctx, inst.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer adapter.Stop(ctx, inst.ID)

	// Wait for mock runtime output in logs
	deadline := time.Now().Add(3 * time.Second)
	var logs string
	for time.Now().Before(deadline) {
		logs, _ = adapter.Logs(ctx, inst.ID, 50)
		if strings.Contains(logs, "MOCK_RUNTIME_ARGS:") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	expected := "--root " + inst.RootfsPath + " --instance-id vm-rt1 -- /opt/gitea/gitea web"
	if !strings.Contains(logs, expected) {
		t.Fatalf("expected droidve-runtime args %q in logs, got %q", expected, logs)
	}
	if strings.Contains(logs, "--fakeroot") {
		t.Fatalf("did not expect --fakeroot when Fakeroot is nil, got %q", logs)
	}
}

func TestPocketLinuxFakerootFalseFlag(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	mockBin := filepath.Join(t.TempDir(), "droidve-runtime")
	script := "#!/bin/sh\necho \"MOCK_RUNTIME_ARGS:$*\"\nsleep 2\n"
	if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write mock runtime: %v", err)
	}

	adapter, err := NewPocketLinuxAdapter(PocketLinuxConfig{
		DataDir:    dataDir,
		RuntimeBin: mockBin,
	})
	if err != nil {
		t.Fatalf("NewPocketLinuxAdapter: %v", err)
	}

	inst, err := adapter.Create(ctx, protocol.InstanceSpec{
		ID:       "vm-gitea1",
		Name:     "gitea-test",
		Adapter:  AdapterPocketLinux,
		Fakeroot: protocol.BoolPtr(false),
		Command:  []string{"/opt/gitea/start-gitea.sh"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if inst.Fakeroot == nil || *inst.Fakeroot != false {
		t.Fatalf("expected Fakeroot=false on InstanceInfo, got %v", inst.Fakeroot)
	}
	if _, err := adapter.Start(ctx, inst.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer adapter.Stop(ctx, inst.ID)

	deadline := time.Now().Add(3 * time.Second)
	var logs string
	for time.Now().Before(deadline) {
		logs, _ = adapter.Logs(ctx, inst.ID, 50)
		if strings.Contains(logs, "MOCK_RUNTIME_ARGS:") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	expected := "--root " + inst.RootfsPath + " --instance-id vm-gitea1 --fakeroot 0 -- /opt/gitea/start-gitea.sh"
	if !strings.Contains(logs, expected) {
		t.Fatalf("expected droidve-runtime args %q in logs, got %q", expected, logs)
	}
}

func TestBlockedGuestIsolation(t *testing.T) {
	ctx := context.Background()
	cfg := PocketLinuxConfig{DataDir: t.TempDir()}
	path := filepath.Join(cfg.DataDir, "instances", "vm-future", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const future = `{"id":"vm-future","auto_start":true,"future_scope":"private"}`
	if err := os.WriteFile(path, []byte(future), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := NewPocketLinuxAdapter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	shell := "/bin/sh"
	if _, err := os.Stat("/system/bin/sh"); err == nil {
		shell = "/system/bin/sh"
	}
	spec := protocol.InstanceSpec{ID: "vm-good", Adapter: AdapterHostExec, Command: []string{shell}}
	if _, err = a.Create(ctx, spec); err != nil {
		t.Fatal(err)
	}
	a, err = NewPocketLinuxAdapter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopAll(ctx)
	if len(a.List()) != 2 {
		t.Fatal("incomplete inventory")
	}
	info, ok := a.Get("vm-future")
	if !ok || !info.SettingsBlocked || info.AutoStart || info.Status != protocol.StateFailed || info.LastError == "" {
		t.Fatal("missing blocked status")
	}
	if _, err = a.Start(ctx, info.ID); err == nil {
		t.Fatal("unexpected start")
	}
	if err = a.Delete(ctx, info.ID); err == nil {
		t.Fatal("unexpected delete")
	}
	spec.ID = info.ID
	if _, err = a.Create(ctx, spec); err == nil {
		t.Fatal("unexpected replacement")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != future {
		t.Fatal("settings changed")
	}
	live, err := a.Start(ctx, "vm-good")
	if err != nil || live.Status != protocol.StateRunning || live.PID <= 0 {
		t.Fatal("healthy guest failed", err)
	}
	t.Log("Secondary shell running. Blocked guest unchanged after start, delete and replacement attempts.")
}

func TestGiteaBootstrap(t *testing.T) {
	src := t.TempDir()
	for _, dir := range []string{"opt/gitea", "var/lib/gitea"} {
		if err := os.MkdirAll(filepath.Join(src, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if err != nil {
		t.Fatal(err)
	}
	spec := protocol.InstanceSpec{ID: "vm-owner", Appliance: "gitea", Command: []string{"/opt/gitea/start-gitea.sh"}, RootfsSource: src}
	if _, err = a.Create(context.Background(), spec); err == nil {
		t.Fatal("missing password accepted")
	}
	const secret = "synthetic test password"
	spec.Env = map[string]string{"DVE_INITIAL_PASSWORD": secret}
	info, err := a.Create(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := info.Env["DVE_INITIAL_PASSWORD"]; ok {
		t.Fatal("credential in inventory")
	}
	cfg, err := os.ReadFile(filepath.Join(filepath.Dir(info.RootfsPath), "config.json"))
	if err != nil || strings.Contains(string(cfg), secret) {
		t.Fatal("unsafe config", err)
	}
	f := filepath.Join(info.RootfsPath, "var/lib/gitea/.initial")
	if b, err := os.ReadFile(f); err != nil || string(b) != secret {
		t.Fatal("missing bootstrap")
	}
	if st, err := os.Stat(f); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("unexpected bootstrap permissions")
	}
	launch, err := os.ReadFile(filepath.Join(info.RootfsPath, "opt/gitea/start-gitea.sh"))
	if err != nil || !strings.Contains(string(launch), "DISABLE_REGISTRATION = true") {
		t.Fatal("expected current launcher")
	}
}
