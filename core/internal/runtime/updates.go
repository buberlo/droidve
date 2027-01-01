package runtime

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

// Only apply launchers embedded in the installed APK. A new rootfs or a
// database migration needs its own tested migration recipe.
type updateStatus struct {
	Binary    *binaryStatus `json:",omitempty"`
	Available bool
	Auto      bool
	Boot      bool
	Pending   bool
	Approval  string
	Detail    string
	Revision  string
	Failed    bool
	Rollback  bool
	RestoreAt string
}

const noLauncherBackup = "Launcher updated without a verified recovery point. Rollback restores only the launch script, not application data."

func (a *PocketLinuxAdapter) update(ctx context.Context, p protocol.RecoveryRequest) (any, error) {
	mi, ok := a.getManaged(p.Instance)
	if !ok {
		return nil, fmt.Errorf("instance missing")
	}
	mi.mu.Lock()
	spec, status := mi.spec, mi.status
	if status == protocol.StateCreating {
		mi.mu.Unlock()
		return nil, fmt.Errorf("wait for installation to finish before managing updates")
	}
	if p.Action == "settings" {
		spec.AutoStart = p.Boot
		spec.AutoUpdate = p.Auto
		if e := saveInstanceConfig(mi.dir, spec); e != nil {
			mi.mu.Unlock()
			return nil, e
		}
		mi.spec = spec
	}
	mi.mu.Unlock()
	result := updateStatus{Failed: status == protocol.StateFailed, Boot: spec.AutoStart, Auto: spec.AutoUpdate, Detail: "No launcher update is available in this APK."}
	pkg, exists := protocol.ServicePackages[spec.Appliance]
	if p.Action == "gitea-patch" {
		return a.patchGitea(ctx, mi, p)
	}
	if len(spec.Command) != 1 {
		return result, nil
	}
	target := "opt/droidve-launch"
	gitea := spec.Appliance == "gitea" && spec.Command[0] == "/opt/gitea/start-gitea.sh"
	if gitea {
		target = "opt/gitea/start-gitea.sh"
	} else if !exists || spec.Command[0] != protocol.ServiceStart {
		return result, nil
	}
	if pkg.Registry != "" && pkg.SHA256 != spec.RootfsSHA256 {
		result.Detail = "A different system image requires a separate data migration."
		return result, nil
	}
	var next []byte
	var e error
	if gitea {
		next, e = protocol.GiteaLauncher()
	} else {
		next, e = pkg.Launcher()
	}
	if e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(mi.rootfsDir)
	if e != nil {
		return nil, e
	}
	defer root.Close()

	if spec.Appliance == "home-assistant" {
		if _, err := root.Stat("opt/ha-python/cryptography/hazmat/bindings/_rust.abi3.so"); err != nil {
			result.Detail = "This installation needs the bundled ARM64 Python package. Install a separate Home Assistant instance before migrating your settings."
			return result, nil
		}
	}
	if spec.Appliance == "audiobookshelf" {
		if _, err := root.Stat("opt/books-node/usr/bin/node"); err != nil {
			result.Detail = "This installation needs a new Alpine Node 24 runtime. Install a separate instance and migrate the library."
			return result, nil
		}
	}
	current, e := readLauncher(root, target)
	if e != nil {
		return nil, e
	}
	old, readErr := readLauncher(root, "opt/droidve-previous")
	result.Rollback = readErr == nil && !bytes.Equal(old, current)
	repoDir := filepath.Join(a.cfg.DataDir, "recovery", spec.ID)
	repo, openErr := vault.Open(repoDir)
	if gitea && p.Action != "automatic" {
		result.Binary = giteaStatus(root, repo, status == protocol.StateStopped)
		if b := result.Binary; b != nil && b.Target != "" {
			b.TotalBytes = giteaBytes
			path := filepath.Join(a.cfg.DataDir, "cache", "patches", giteaTarget+".partial")
			if info, e := os.Lstat(path); e == nil && info.Mode().IsRegular() && info.Size() <= giteaBytes {
				b.CachedBytes = info.Size()
			}
		}
	}
	marker := filepath.Join(mi.dir, "launcher-recovery")
	stamp, stampErr := os.ReadFile(marker)
	if result.Rollback && stampErr == nil && len(stamp) == 0 {
		result.Detail = noLauncherBackup
	}
	if readErr == nil && openErr == nil {
		pair := fmt.Sprintf("%x:%x", sha256.Sum256(old), sha256.Sum256(current))
		reverse := fmt.Sprintf("%x:%x", sha256.Sum256(current), sha256.Sum256(old))
		for _, point := range repo.Points {
			if point.At.Format(time.RFC3339Nano) != string(stamp) {
				continue
			}
			// Older workers exchanged the two scripts on rollback. A reversed
			// pair means this point has already been used to go back.
			if point.BeforeUpdate == reverse {
				result.Rollback = false
			}
			restored := bytes.Equal(current, old) && strings.HasPrefix(point.BeforeUpdate, fmt.Sprintf("%x:", sha256.Sum256(current)))
			if point.BeforeUpdate == pair || point.BeforeUpdate == reverse || restored {
				result.RestoreAt = point.At.Format(time.RFC3339Nano)
				break
			}
		}
	}
	// Recovery operations are serialized by recoveryMu. A paused attempt issues
	// one short-lived approval bound to this guest and launcher pair.
	if p.Action == "rollback" {
		mi.updateApproval = ""
		if !result.Rollback {
			return nil, fmt.Errorf("no previous launcher")
		}
		mi.mu.Lock()
		defer mi.mu.Unlock()
		if mi.pid != 0 || mi.archiving || (mi.status != protocol.StateStopped && mi.status != protocol.StateFailed) {
			return nil, fmt.Errorf("stop service first")
		}
		// A restart must never reinstall the bad launcher after rollback.
		// Persist manual policy first. If the swap fails, keep it paused.
		if mi.spec.AutoUpdate {
			manual := mi.spec
			manual.AutoUpdate = false
			if e = saveInstanceConfig(mi.dir, manual); e != nil {
				return nil, fmt.Errorf("could not disable automatic updates, launcher unchanged: %w", e)
			}
			mi.spec = manual
		}
		// Keep the known previous script in both slots. Exchanging them
		// would allow a repeated rollback request to reinstate the failed one.
		if e = replaceLauncher(root, target, old, old); e != nil {
			return nil, fmt.Errorf("launcher rollback failed, automatic updates are disabled: %w", e)
		}
		result.Auto = false
		result.Rollback = false
		result.Detail = "Launcher rolled back. Automatic updates disabled. Restore data separately if needed."
		return result, nil
	}
	if bytes.Equal(next, current) {
		mi.failedRevision, mi.failedBackup = "", ""
		return result, nil
	}
	result.Available = true
	result.Revision = fmt.Sprintf("%x:%x", sha256.Sum256(current), sha256.Sum256(next))
	if mi.failedRevision != result.Revision {
		mi.failedRevision, mi.failedBackup = "", ""
	}
	pause := func(detail string) {
		result.Pending = true
		result.Detail = detail
		if p.Action != "automatic" && p.Action != "scan" {
			result.Approval = rand.Text()
			mi.updateApproval = result.Revision + ":" + result.Approval
			mi.approvalUntil = time.Now().Add(5 * time.Minute)
		}
	}
	result.Detail = "A bundled launcher update is available. The application version stays unchanged."
	if status != protocol.StateStopped {
		result.Detail += " Stop the service before installing."
		return result, nil
	}
	e = openErr
	if p.Action != "apply" && p.Action != "automatic" {
		if e != nil {
			pause("Update paused. Configure incremental backups or approve this update once without a backup.")
		} else if mi.failedRevision == result.Revision {
			pause(mi.failedBackup)
		}
		return result, nil
	}
	if p.Action == "automatic" && !spec.AutoUpdate {
		return result, nil
	}
	if p.Action == "apply" && p.Revision != result.Revision {
		return nil, fmt.Errorf("update changed, check again")
	}
	if p.Action == "apply" && p.Once {
		if p.Approval == "" || mi.updateApproval != result.Revision+":"+p.Approval || !time.Now().Before(mi.approvalUntil) {
			return nil, fmt.Errorf("approval expired or used, check again")
		}
		mi.updateApproval = ""
	}
	verifiedAt := ""
	reason := "The backup repository is unavailable. Check storage and backup settings."
	if e == nil {
		reason = "The recovery point could not be saved. Check free space and storage access."
		e = a.capture(ctx, repo, spec.ID, result.Revision)
		if e == nil {
			reason = "The new recovery point failed verification."
			saved, err := vault.Open(repoDir)
			if err != nil || len(saved.Points) == 0 || len(repo.Points) == 0 || saved.Points[0].BeforeUpdate != result.Revision || !saved.Points[0].At.Equal(repo.Points[0].At) {
				e = fmt.Errorf("missing saved recovery point")
			} else {
				saved.Points = saved.Points[:1]
				e = saved.Audit(ctx)
				if e == nil {
					verifiedAt = saved.Points[0].At.Format(time.RFC3339Nano)
				}
			}
		}
	}
	if e != nil && !(p.Action == "apply" && p.Once) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if openErr == nil {
			mi.failedRevision, mi.failedBackup = result.Revision, "Update paused. "+reason
		}
		pause("Update paused. " + reason)
		return result, nil
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	mi.mu.Lock()
	defer mi.mu.Unlock()
	if mi.status != protocol.StateStopped {
		return nil, fmt.Errorf("service started during backup")
	}
	if latest, err := readLauncher(root, target); err != nil || !bytes.Equal(latest, current) {
		return nil, fmt.Errorf("launcher changed during backup, check again")
	}
	mi.updateApproval = ""
	// Do not associate an older backup with a repeated update after rollback.
	if e = installLauncher(root, target, current, next, marker, verifiedAt); e != nil {
		return nil, e
	}
	mi.failedRevision, mi.failedBackup = "", ""
	result.RestoreAt = verifiedAt
	result.Detail = "Bundled launcher updated. The previous launcher is available for rollback."
	if verifiedAt == "" {
		result.Detail = noLauncherBackup
	}
	result.Available = false
	result.Pending = false
	result.Rollback = true
	return result, nil
}

func installLauncher(root *os.Root, target string, current, next []byte, marker, stamp string) error {
	previous, err := os.ReadFile(marker)
	absent := os.IsNotExist(err)
	if err != nil && !absent {
		return err
	}
	writeStamp := func(data []byte) error {
		tmp := marker + ".new"
		if err := os.WriteFile(tmp, data, 0600); err != nil {
			return err
		}
		defer os.Remove(tmp)
		return os.Rename(tmp, marker)
	}
	if err := writeStamp([]byte(stamp)); err != nil {
		return err
	}
	if err := replaceLauncher(root, target, current, next); err != nil {
		if absent {
			return errors.Join(err, os.Remove(marker))
		}
		return errors.Join(err, writeStamp(previous))
	}
	return nil
}

func replaceLauncher(root *os.Root, target string, prev, next []byte) error {
	if !bytes.HasPrefix(next, []byte("#!/bin/sh\n")) || len(next) < 20 {
		return fmt.Errorf("invalid launcher")
	}
	stage := "opt/.launch-new"
	save := "opt/.launch-backup"
	for _, file := range []string{stage, save} {
		if err := root.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := root.WriteFile(save, prev, 0700); err != nil {
		return err
	}
	if err := root.WriteFile(stage, next, 0700); err != nil {
		return err
	}
	defer root.Remove(stage)
	defer root.Remove(save)
	const prior = "opt/droidve-previous"
	// Keep the older rollback file until both renames succeed.
	spare := "opt/.launch-prior-" + rand.Text()
	previous, err := readLauncher(root, prior)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	hadPrior := err == nil
	if hadPrior {
		if err = root.WriteFile(spare, previous, 0700); err != nil {
			root.Remove(spare)
			return err
		}
	}
	if err = root.Rename(save, prior); err == nil {
		err = root.Rename(stage, target)
		if err == nil {
			if hadPrior {
				root.Remove(spare)
			}
			return nil
		}
		if !hadPrior {
			return errors.Join(err, root.Remove(prior))
		}
		return errors.Join(err, root.Rename(spare, prior))
	}
	if hadPrior {
		return errors.Join(err, root.Remove(spare))
	}
	return err
}

// Keep approval tokens and recovery metadata out of the cluster heartbeat.
func (mi *managedInstance) recordUpdate(action string, result updateStatus) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	if action != "gitea-patch" {
		mi.rollbackReady = result.Rollback
	}
	if action == "rollback" {
		mi.rollbackReady = false
		mi.lastScan = time.Time{}
		mi.updateNotice = "Launcher rolled back"
		return
	}
	if action == "automatic" {
		// An idle automatic check skips the binary hash. Preserve the last full scan.
		if result.Pending {
			mi.updateNotice = "Launcher update paused"
		} else if result.Revision != "" && !result.Available {
			mi.lastScan = time.Time{}
			mi.updateNotice = ""
		}
		return
	}
	mi.lastScan = time.Now()
	mi.updateNotice = ""
	switch {
	case result.Pending:
		mi.updateNotice = "Launcher update paused"
	case result.Available:
		mi.updateNotice = "Launcher update available"
	case result.Binary != nil && result.Binary.Target != "":
		mi.updateNotice = "Optional Gitea patch"
	}
}

// A running guest can change files between scans. Never wait for a pipe
// writer or allocate memory based on the guest's advertised file size.
func openUpdateFile(root *os.Root, path string, limit int64) (*os.File, error) {
	before, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > limit {
		return nil, fmt.Errorf("invalid update file")
	}
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !os.SameFile(before, st) || !st.Mode().IsRegular() || st.Size() > limit {
		f.Close()
		return nil, fmt.Errorf("invalid update file")
	}
	return f, nil
}
func readLauncher(root *os.Root, path string) ([]byte, error) {
	const limit = 1 << 20
	f, err := openUpdateFile(root, path, limit)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return nil, fmt.Errorf("launcher exceeds size limit")
	}
	return data, err
}
