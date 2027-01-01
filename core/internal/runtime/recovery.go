package runtime

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

func (a *PocketLinuxAdapter) Recovery(ctx context.Context, p protocol.RecoveryRequest) (any, error) {
	return a.recovery(ctx, p, false)
}
func (a *PocketLinuxAdapter) recovery(ctx context.Context, p protocol.RecoveryRequest, scan bool) (any, error) {
	if !a.recoveryMu.TryLock() {
		return nil, fmt.Errorf("another recovery operation is in progress")
	}
	defer a.recoveryMu.Unlock()
	if a.patchOwner != "" && (p.Instance == a.patchOwner || p.Action == "gitea-patch") {
		return nil, fmt.Errorf("Gitea patch in progress")
	}
	if !guestName.MatchString(p.Instance) {
		return nil, fmt.Errorf("invalid instance")
	}
	switch p.Action {
	case "gitea-patch", "settings", "check", "apply", "automatic", "rollback":
		if scan {
			p.Action = "scan"
		}
		value, err := a.update(ctx, p)
		if mi, ok := a.getManaged(p.Instance); ok {
			if result, ok := value.(updateStatus); ok && err == nil {
				mi.recordUpdate(p.Action, result)
			} else if scan || p.Action == "automatic" {
				mi.mu.Lock()
				mi.updateNotice = "Update check failed"
				mi.mu.Unlock()
			}
		}
		return value, err
	}
	dir := filepath.Join(a.cfg.DataDir, "recovery", p.Instance)
	r, e := vault.Open(dir)
	if p.Action == "init" {
		if !os.IsNotExist(e) {
			return nil, fmt.Errorf("existing recovery index")
		}
		if _, ok := a.getManaged(p.Instance); !ok {
			return nil, fmt.Errorf("missing instance")
		}
		r, e = vault.Init(dir, p.Password, p.Recipient, p.Keep, p.Hours)
	}
	if e != nil {
		if p.Action == "status" && os.IsNotExist(e) {
			return map[string]bool{"configured": false}, nil
		}
		return nil, e
	}
	switch p.Action {
	case "status", "init":
	case "policy":
		if p.Keep < 1 || p.Keep > 30 || p.Hours < 0 || p.Hours > 720 {
			return nil, fmt.Errorf("invalid recovery policy")
		}
		r.Keep = p.Keep
		r.Hours = p.Hours
		if e = r.Save(); e != nil {
			return nil, e
		}
	case "capture", "scheduled":
		if p.Action == "scheduled" && len(r.Points) > 0 && time.Since(r.LastAudit) >= 7*24*time.Hour {
			err := r.Audit(ctx)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			r.LastAudit = time.Now().UTC()
			r.AuditError = ""
			if err != nil {
				r.AuditError = err.Error()
			}
			if e = r.Save(); e != nil {
				return nil, e
			}
		}
		if p.Action == "scheduled" && (r.Hours == 0 || time.Since(r.LastAttempt) < time.Duration(r.Hours)*time.Hour) {
			return nil, nil
		}
		r.LastAttempt = time.Now().UTC()
		r.LastError = ""
		e = a.capture(ctx, r, p.Instance, "")
		if e != nil {
			r.LastError = e.Error()
		}
		if err := r.Save(); err != nil {
			return nil, err
		}
		if e != nil {
			return nil, e
		}
	case "restore", "verify":
		at, e := time.Parse(time.RFC3339Nano, p.At)
		if e != nil {
			return nil, e
		}
		if p.Action == "verify" {
			if e = a.trialRestore(ctx, r, p, at); e != nil {
				return nil, e
			}
			r.LastTrial = time.Now().UTC()
			r.TrialPoint = at
			if e = r.Save(); e != nil {
				return nil, e
			}
			break
		}
		f, e := os.CreateTemp(a.cfg.DataDir, ".point-")
		if e != nil {
			return nil, e
		}
		defer os.Remove(f.Name())
		gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
		e = r.Restore(ctx, at, p.Password, p.Kit, gz)
		if err := gz.Close(); e == nil {
			e = err
		}
		if err := f.Close(); e == nil {
			e = err
		}
		if e != nil {
			return nil, e
		}
		if st, e := os.Stat(f.Name()); e != nil || st.Size() > protocol.MaxBackupBytes {
			return nil, fmt.Errorf("compressed recovery exceeds 8 GiB")
		}
		return a.restoreCopy(f.Name(), protocol.BackupChunk{Name: p.Name, Port: p.Port, ModelID: p.ModelID, PostgresID: p.PostgresID, RedisID: p.RedisID})
	default:
		return nil, fmt.Errorf("unknown recovery action")
	}
	for i := range r.Points {
		r.Points[i].Blocks = nil
	}
	return map[string]any{"configured": true, "hours": r.Hours, "keep": r.Keep, "points": r.Points, "lastError": r.LastError, "auditError": r.AuditError, "lastAudit": r.LastAudit, "lastTrial": r.LastTrial, "trialPoint": r.TrialPoint}, nil
}

func (a *PocketLinuxAdapter) capture(ctx context.Context, r *vault.Repository, id, revision string) error {
	mi, ok := a.getManaged(id)
	if !ok {
		return fmt.Errorf("guest missing")
	}
	mi.mu.Lock()
	if mi.status != protocol.StateStopped || mi.archiving || mi.pid != 0 {
		mi.mu.Unlock()
		return fmt.Errorf("stop service before offline capture")
	}
	mi.archiving = true
	mi.mu.Unlock()
	defer func() { mi.mu.Lock(); mi.archiving = false; mi.mu.Unlock() }()
	return a.captureStopped(ctx, r, mi, revision)
}

// The caller holds recoveryMu and has reserved the stopped instance with archiving.
func (a *PocketLinuxAdapter) captureStopped(ctx context.Context, r *vault.Repository, mi *managedInstance, revision string) error {
	_, free := readDiskMB(a.cfg.DataDir)
	if free > 0 && free < 1024 {
		return fmt.Errorf("less than 1 GiB free")
	}
	rd, wr := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tw := tar.NewWriter(wr)
		err := writeGuestTree(tw, mi.dir, []string{"config.json", "rootfs", "data"})
		if e := tw.Close(); err == nil {
			err = e
		}
		wr.CloseWithError(err)
	}()
	e := r.CaptureForUpdate(ctx, rd, revision)
	rd.Close()
	<-done
	if e != nil {
		_ = r.Prune()
	}
	return e
}

// Inspect bundled revisions without issuing or replacing a user's one-time approval.
func (a *PocketLinuxAdapter) scanUpdates(ctx context.Context, id string) {
	mi, ok := a.getManaged(id)
	if !ok {
		return
	}
	mi.mu.Lock()
	due := mi.status != protocol.StateCreating && mi.spec.Appliance != "" && !mi.archiving && time.Since(mi.lastScan) >= 6*time.Hour
	mi.mu.Unlock()
	if due {
		_, _ = a.recovery(ctx, protocol.RecoveryRequest{Instance: id, Action: "check"}, true)
	}
}
func (a *PocketLinuxAdapter) Scheduled(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for _, g := range a.List() {
			a.scanUpdates(ctx, g.ID)
			if g.AutoUpdate && g.Status == protocol.StateStopped {
				_, _ = a.Recovery(ctx, protocol.RecoveryRequest{Instance: g.ID, Action: "automatic"})
			}
		}
		entries, _ := os.ReadDir(filepath.Join(a.cfg.DataDir, "recovery"))
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			// Do not let a retained repository for a removed guest contend
			// with live snapshots. Skip idle schedules before taking the lock.
			if _, ok := a.getManaged(entry.Name()); !ok {
				continue
			}
			repo, err := vault.Open(filepath.Join(a.cfg.DataDir, "recovery", entry.Name()))
			if err != nil {
				continue
			}
			due := repo.Hours > 0 && time.Since(repo.LastAttempt) >= time.Duration(repo.Hours)*time.Hour
			audit := len(repo.Points) > 0 && time.Since(repo.LastAudit) >= 7*24*time.Hour
			if due || audit {
				_, _ = a.Recovery(ctx, protocol.RecoveryRequest{Instance: entry.Name(), Action: "scheduled"})
			}
		}
	}
}

// Exercise the real extraction path without publishing a guest or replacing
// data. Read the full stream to authenticate the end of the last block.
func (a *PocketLinuxAdapter) trialRestore(ctx context.Context, r *vault.Repository, p protocol.RecoveryRequest, at time.Time) error {
	stage, e := os.MkdirTemp(a.cfg.DataDir, ".trial-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	limit := int64(16 << 30)
	if _, free := readDiskMB(stage); free > 0 {
		limit = min(limit, int64(free-512)<<20)
	}
	for _, point := range r.Points {
		if point.At.Equal(at) && point.Bytes > limit {
			return fmt.Errorf("insufficient space for trial restore")
		}
	}
	rd, wr := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := r.Restore(ctx, at, p.Password, p.Kit, wr)
		wr.CloseWithError(err)
		done <- err
	}()
	e = unpackGuestTree(rd, stage, limit)
	rd.Close()
	err := <-done
	if e != nil {
		return e
	}
	if err != nil {
		return err
	}
	b, e := os.ReadFile(filepath.Join(stage, "config.json"))
	var spec protocol.InstanceSpec
	if e != nil || !protocol.CompatibleSettings(b, &spec) || spec.ID != p.Instance {
		return fmt.Errorf("trial guest identity mismatch")
	}
	for _, sub := range []string{"rootfs", "data"} {
		if st, e := os.Lstat(filepath.Join(stage, sub)); e != nil || !st.IsDir() {
			return fmt.Errorf("missing guest directory")
		}
	}
	return nil
}
