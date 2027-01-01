package runtime

import (
	"bytes"
	"context"
	"errors"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestUpdateApprovalExpires(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	g, e := a.Create(context.Background(), protocol.InstanceSpec{Name: "sample", Command: []string{"/bin/sh"}})
	if e != nil {
		t.Fatal(e)
	}
	mi, _ := a.getManaged(g.ID)
	mi.spec.Appliance = "navidrome"
	mi.spec.Command = []string{protocol.ServiceStart}
	os.MkdirAll(filepath.Join(mi.rootfsDir, "opt"), 0700)
	file := filepath.Join(mi.rootfsDir, "opt/droidve-launch")
	prior := "#!/bin/sh\necho previous\n"
	os.WriteFile(file, []byte(prior), 0700)
	req := protocol.RecoveryRequest{Instance: g.ID}
	run := func(action string) updateStatus {
		req.Action = action
		value, err := a.Recovery(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return value.(updateStatus)
	}
	initial := run("check")
	if !initial.Pending {
		t.Fatal("not paused")
	}
	req.Revision = initial.Revision
	retry := run("apply")
	if !retry.Pending || retry.Approval == "" {
		t.Fatal("applied without backup")
	}
	req.Once = true
	req.Approval = initial.Approval
	if _, err := a.Recovery(context.Background(), req); err == nil {
		t.Fatal("superseded approval allowed")
	}
	req.Approval = retry.Approval
	mi.approvalUntil = time.Now().Add(-time.Second)
	if _, err := a.Recovery(context.Background(), req); err == nil {
		t.Fatal("expired approval allowed")
	}
	req.Approval = run("check").Approval
	mi.lastScan = time.Time{}
	a.scanUpdates(context.Background(), g.ID)
	if a.List()[0].UpdateNotice != "Launcher update paused" {
		t.Fatal("missing pause notice")
	}
	if applied := run("apply"); applied.Pending || applied.Detail != noLauncherBackup || applied.RestoreAt != "" {
		t.Fatal("missing one-time approval outcome")
	}
	if check := run("check"); check.Detail != noLauncherBackup || !check.Rollback || check.RestoreAt != "" {
		t.Fatal("lost rollback limitation after recheck")
	}
	req.Once = false
	run("rollback")
	req.Once = true
	req.Action = "apply"
	if _, err := a.Recovery(context.Background(), req); err == nil {
		t.Fatal("replayed approval allowed after rollback")
	}
	req.Once = false
	b, _ := os.ReadFile(file)
	if string(b) != prior || !run("apply").Pending {
		t.Fatal("rollback or approval failed")
	}
}

func TestGiteaAndNextcloudUpdatePolicy(t *testing.T) {
	ctx := context.Background()
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range []string{"gitea", "nextcloud"} {
		t.Run(app, func(t *testing.T) {
			g, err := a.Create(ctx, protocol.InstanceSpec{Name: app, Command: []string{"/bin/sh"}})
			if err != nil {
				t.Fatal(err)
			}
			mi, _ := a.getManaged(g.ID)
			mi.spec.Appliance = app
			mi.spec.Command = []string{protocol.ServiceStart}
			mi.spec.RootfsSHA256 = protocol.ServicePackages[app].SHA256
			if app == "gitea" {
				mi.spec.Command = []string{"/opt/gitea/start-gitea.sh"}
			}
			path := filepath.Join(mi.rootfsDir, mi.spec.Command[0])
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			prior := []byte("#!/bin/sh\necho previous\n")
			if err = os.WriteFile(path, prior, 0700); err != nil {
				t.Fatal(err)
			}
			run := func(action string) updateStatus {
				v, err := a.Recovery(ctx, protocol.RecoveryRequest{Instance: g.ID, Action: action, Auto: app == "gitea"})
				if err != nil {
					t.Fatal(err)
				}
				return v.(updateStatus)
			}
			a.scanUpdates(ctx, g.ID)
			if mi.updateApproval != "" || mi.updateNotice != "Launcher update paused" || mi.lastScan.IsZero() {
				t.Fatal("unsafe passive scan", mi.updateNotice)
			}
			if app == "gitea" {
				run("settings")
			}
			if r := run("automatic"); r.Pending != (app == "gitea") || !r.Available || r.Approval != "" {
				t.Fatal("unsafe automatic attempt", r)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, prior) {
				t.Fatal("missing backup changed script")
			}
			pub, _, err := vault.Kit()
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.Recovery(ctx, protocol.RecoveryRequest{Instance: g.ID, Action: "init", Password: "a test recovery password", Keep: 2, Recipient: pub}); err != nil {
				t.Fatal(err)
			}
			result := run("automatic")
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			repo, err := vault.Open(filepath.Join(a.cfg.DataDir, "recovery", g.ID))
			if err != nil {
				t.Fatal(err)
			}
			if app == "nextcloud" {
				if !bytes.Equal(got, prior) || !result.Available || len(repo.Points) != 0 {
					t.Fatal("manual policy ignored")
				}
				return
			}
			want, err := protocol.GiteaLauncher()
			if err != nil || !bytes.Equal(got, want) || result.Available || !result.Rollback || len(repo.Points) != 1 {
				t.Fatal("Gitea auto update failed", result)
			}
			if err = repo.Audit(ctx); err != nil {
				t.Fatal(err)
			}
			if rolled := run("rollback"); rolled.Auto || rolled.Rollback || rolled.RestoreAt != result.RestoreAt {
				t.Fatal("rollback returned stale controls")
			}
			if checked := run("check"); checked.Rollback || checked.RestoreAt != result.RestoreAt || checked.RestoreAt == "" {
				t.Fatal("rollback lost the verified recovery point or offered a second rollback")
			}
			if mi.spec.AutoUpdate {
				t.Fatal("automatic updates still enabled")
			}
			if got, err = os.ReadFile(path); err != nil || !bytes.Equal(got, prior) {
				t.Fatal("wrong rollback target")
			}
			// Simulate an older worker that swapped the two launchers.
			if err = os.WriteFile(filepath.Join(mi.rootfsDir, "opt/droidve-previous"), want, 0700); err != nil {
				t.Fatal(err)
			}
			if legacy := run("check"); legacy.Rollback || legacy.RestoreAt != result.RestoreAt {
				t.Fatal("legacy reversed launcher pair incorrectly offered a rollback")
			}
			if _, err = a.Recovery(ctx, protocol.RecoveryRequest{Instance: g.ID, Action: "rollback"}); err == nil {
				t.Fatal("legacy rollback replay accepted")
			}
			if err = os.WriteFile(path, []byte("#!/bin/sh\necho unrelated\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if unrelated := run("check"); unrelated.RestoreAt != "" {
				t.Fatal("unrelated launcher linked to the old recovery point")
			}

		})
	}
}

func TestFailedLauncherSwapPreservesRollback(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.Mkdir("opt", 0700); err != nil {
		t.Fatal(err)
	}
	old := []byte("#!/bin/sh\necho rollback\n")
	current := []byte("#!/bin/sh\necho current\n")
	next := []byte("#!/bin/sh\necho updated\n")
	marker := filepath.Join(dir, "launcher-recovery")
	if err = os.WriteFile(marker, []byte("previous-point"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = root.WriteFile("opt/droidve-previous", old, 0700); err != nil {
		t.Fatal(err)
	}
	// Missing destination directory forces the last rename to fail.
	if err := installLauncher(root, "opt/missing/start", current, next, marker, "new-point"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing destination directory, got %v", err)
	}
	for path, want := range map[string][]byte{"opt/droidve-previous": old, "launcher-recovery": []byte("previous-point")} {
		got, err := root.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s changed after failure: %q, %v", path, got, err)
		}
	}
}

func TestRollbackPolicyWriteFailure(t *testing.T) {
	ctx := context.Background()
	cfg := PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"}
	a, err := NewPocketLinuxAdapter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	const command = "/opt/gitea/start-gitea.sh"
	guest, err := a.Create(ctx, protocol.InstanceSpec{Name: "fixture", Appliance: "gitea", RootfsSource: giteaUpdateFixture(t), Env: map[string]string{"DVE_INITIAL_PASSWORD": "temporary-fixture-password"}, Command: []string{command}, AutoUpdate: true})
	if err != nil {
		t.Fatal(err)
	}
	mi, _ := a.getManaged(guest.ID)
	live := filepath.Join(mi.rootfsDir, command)
	previous := filepath.Join(mi.rootfsDir, "opt/droidve-previous")
	current := []byte("#!/bin/sh\necho current\n")
	old := []byte("#!/bin/sh\necho previous\n")
	if err = os.MkdirAll(filepath.Dir(live), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{live: current, previous: old} {
		if err = os.WriteFile(name, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	assertPair := func(first, second []byte) {
		t.Helper()
		for name, want := range map[string][]byte{live: first, previous: second} {
			got, err := os.ReadFile(name)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("launcher changed unexpectedly: %s", filepath.Base(name))
			}
		}
	}
	rollback := protocol.RecoveryRequest{Instance: guest.ID, Action: "rollback"}
	// A directory in the config destination forces the final settings rename to fail.
	config := filepath.Join(mi.dir, "config.json")
	if err = os.Rename(config, config+".saved"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Recovery(ctx, rollback); err == nil {
		t.Fatal("ignored settings failure")
	}
	assertPair(current, old)
	if !mi.spec.AutoUpdate {
		t.Fatal("policy diverged from saved settings")
	}
	t.Log("Settings failure preserved both launchers and the original policy")
	if err = os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(config+".saved", config); err != nil {
		t.Fatal(err)
	}
	// Refuse the launcher swap after saving the manual policy.
	block := filepath.Join(mi.rootfsDir, "opt/.launch-new")
	if err = os.Mkdir(block, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(block, "occupied"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Recovery(ctx, rollback); err == nil {
		t.Fatal("ignored swap failure")
	}
	assertPair(current, old)
	reload := func() {
		t.Helper()
		a, err = NewPocketLinuxAdapter(cfg)
		if err != nil {
			t.Fatal(err)
		}
		m, ok := a.getManaged(guest.ID)
		if !ok || m.spec.AutoUpdate {
			t.Fatal("automatic updates re-enabled on reload")
		}
	}
	reload()
	t.Log("Failed swap retained both scripts and paused automatic updates after reload")
	if err = os.Remove(filepath.Join(block, "occupied")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(block); err != nil {
		t.Fatal(err)
	}
	failed, _ := a.getManaged(guest.ID)
	failed.status = protocol.StateFailed
	failed.pid = 17
	if _, err = a.Recovery(ctx, rollback); err == nil {
		t.Fatal("rolled back a live process")
	}
	failed.pid = 0
	failed.archiving = true
	if _, err = a.Recovery(ctx, rollback); err == nil {
		t.Fatal("rolled back a reserved guest")
	}
	failed.archiving = false
	if _, err = a.Recovery(ctx, rollback); err != nil {
		t.Fatal(err)
	}
	reload()
	if _, err = a.Recovery(ctx, protocol.RecoveryRequest{Instance: guest.ID, Action: "automatic"}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Recovery(ctx, rollback); err == nil {
		t.Fatal("duplicate rollback reactivated the failed launcher")
	}
	assertPair(old, old)
	t.Log("Retry restored prior launcher and it survived the next automatic check")
}

func giteaUpdateFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"opt/gitea", "var/lib/gitea"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestUpdateScanFiles(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	t.Run("named-pipe", func(t *testing.T) {
		if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0600); err != nil {
			if os.IsPermission(err) {
				t.Skip("Named pipe creation denied by test environment")
			}
			t.Fatal(err)
		}
		if _, err := readLauncher(root, "pipe"); err == nil {
			t.Fatal("accepted named pipe")
		}
	})
	if err := root.WriteFile("large", make([]byte, 1<<20+1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("script", []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("script", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".", "large", "alias"} {
		if _, err := readLauncher(root, name); err == nil {
			t.Fatal("accepted", name)
		}
	}
	if data, err := readLauncher(root, "script"); err != nil || string(data) != "ok" {
		t.Fatal("valid launcher rejected", err)
	}
}

func TestBackupFailureNoticeBoundToRevision(t *testing.T) {
	ctx := context.Background()
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	g, err := a.Create(ctx, protocol.InstanceSpec{Name: "sample", Command: []string{"/bin/sh"}})
	if err != nil {
		t.Fatal(err)
	}
	mi, _ := a.getManaged(g.ID)
	mi.spec.Appliance = "navidrome"
	mi.spec.Command = []string{protocol.ServiceStart}
	mi.spec.AutoUpdate = true
	path := filepath.Join(mi.rootfsDir, protocol.ServiceStart)
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	pub, _, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	run := func(action string) any {
		v, e := a.Recovery(ctx, protocol.RecoveryRequest{Instance: g.ID, Action: action, Password: "temporary test passphrase", Keep: 2, Recipient: pub})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	run("init")
	run("capture")
	dir := filepath.Join(a.cfg.DataDir, "recovery", g.ID)
	repo, err := vault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, repo.Points[0].Blocks[0].Stored)); err != nil {
		t.Fatal(err)
	}
	paused := run("automatic").(updateStatus)
	if !paused.Pending || paused.Approval != "" {
		t.Fatal("missing pause or unsolicited approval")
	}
	reopened := run("check").(updateStatus)
	if !reopened.Pending || reopened.Detail != paused.Detail || reopened.Approval == "" {
		t.Fatal("pause lost after reopening")
	}
	if err = os.WriteFile(path, []byte("different launcher"), 0700); err != nil {
		t.Fatal(err)
	}
	changed := run("check").(updateStatus)
	if changed.Pending || changed.Approval != "" || changed.Revision == paused.Revision {
		t.Fatal("pause transferred to another revision")
	}
}

func TestWorkerPathsResolvedBeforeGuestChdir(t *testing.T) {
	t.Chdir(t.TempDir())
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{RuntimeBin: "./runtime", ExtractBin: "./extract"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{a.cfg.DataDir, a.cfg.RuntimeBin, a.cfg.ExtractBin, a.instRoot} {
		if !filepath.IsAbs(name) {
			t.Fatalf("relative worker path %q", name)
		}
	}
}

func TestSkipInstallingService(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	g, e := a.Create(t.Context(), protocol.InstanceSpec{Name: "photo", Command: []string{"/bin/sh"}})
	if e != nil {
		t.Fatal(e)
	}
	mi, _ := a.getManaged(g.ID)
	mi.status = protocol.StateCreating
	mi.spec.Appliance = "immich"
	mi.spec.RootfsSHA256 = protocol.ServicePackages["immich"].SHA256
	mi.spec.Command = []string{protocol.ServiceStart}
	a.scanUpdates(t.Context(), g.ID)
	if mi.updateNotice != "" || !mi.lastScan.IsZero() {
		t.Fatal("scanned unfinished launcher")
	}
	if _, err := a.Recovery(t.Context(), protocol.RecoveryRequest{Instance: g.ID, Action: "settings", Auto: true}); err == nil || mi.spec.AutoUpdate {
		t.Fatal("settings changed during creation")
	}
	mi.status = protocol.StateStopped
	a.scanUpdates(t.Context(), g.ID)
	if mi.updateNotice != "Update check failed" {
		t.Fatal("real missing launcher suppressed", mi.updateNotice)
	}
}
