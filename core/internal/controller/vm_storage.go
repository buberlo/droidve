package controller

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Only the host can register disk roots. Remote callers select a label.
// A random volume marker and VM-specific basename prevent fallback to
// internal storage when the removable volume is missing or swapped.
func storageRoots() map[string]string {
	roots := map[string]string{}
	var candidates map[string]string
	raw := []byte(os.Getenv("DROIDVE_STORAGE"))
	if file := os.Getenv("DROIDVE_STORAGE_FILE"); file != "" {
		var err error
		raw, err = os.ReadFile(file)
		if err != nil {
			return roots
		}
	}
	if json.Unmarshal(raw, &candidates) != nil {
		return roots
	}
	for label, path := range candidates {
		if !exchangeName.MatchString(label) || !filepath.IsAbs(path) || strings.ContainsAny(path, ",\n") {
			continue
		}
		info, err := os.Lstat(path)
		if err == nil && info.IsDir() {
			roots[label] = path
		}
	}
	return roots
}
func volumeKey(root string, create bool) (string, error) {
	file := filepath.Join(root, ".droidve-volume")
	if create {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, err = fmt.Fprintf(f, "%x", randBytesVM())
			if err == nil {
				err = f.Sync()
			}
			f.Close()
			if err != nil {
				return "", err
			}
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() != 16 {
		return "", fmt.Errorf("invalid volume marker")
	}
	b, err := os.ReadFile(file)
	if err != nil || !vmName.Match(b) {
		return "", fmt.Errorf("volume marker unavailable")
	}
	return string(b), nil
}
func (h *vmHost) diskPath(id string, m *machine, create bool) (string, error) {
	if m.Storage == "" {
		path := filepath.Join(h.root, id, "disk.raw")
		if !create && !validDisk(path, m.Disk) {
			return "", fmt.Errorf("internal disk missing or size changed")
		}
		return path, nil
	}
	root, ok := storageRoots()[m.Storage]
	if !ok {
		return "", fmt.Errorf("storage %q offline", m.Storage)
	}
	key, err := volumeKey(root, create)
	if err != nil {
		return "", err
	}
	if create {
		m.Volume = key
	} else if m.Volume != key {
		return "", fmt.Errorf("different volume attached")
	}
	path := filepath.Join(root, id+".raw")
	if !create {
		if !validDisk(path, m.Disk) {
			return "", fmt.Errorf("missing or changed disk")
		}
	}
	return path, nil
}

// A removable drive can vanish without a network peer disconnect event.
// Stop watching with this specific process, even if the same VM restarts.
func (h *vmHost) watchVolume(id string, m machine, proc *exec.Cmd, done <-chan struct{}) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if _, err := h.diskPath(id, &m, false); err == nil {
				continue
			}
			if h.pauseMissingVolume(id, m, proc) {
				return
			}
		}
	}
}

func (h *vmHost) pauseMissingVolume(id string, m machine, proc *exec.Cmd) bool {
	h.Lock()
	defer h.Unlock()
	if h.procs[id] != proc {
		return true
	}
	if !h.paused[id] {
		if err := h.control(id, m, "pause"); err != nil {
			h.errors[id] = "Removable disk lost. Pause not confirmed. Check the console."
			return false
		}
	}
	h.errors[id] = "Removable disk lost. Reconnect the original disk and verify it before resuming."
	return false
}

// A network export represents a fixed disk. Its capacity does not imply
// knowledge of the remaining space on the backing NAS.
type diskTarget struct {
	Online   bool
	Capacity uint64
	Free     *uint64
}

func localTarget(path string) diskTarget {
	var fs syscall.Statfs_t
	t := diskTarget{Online: true}
	if syscall.Statfs(path, &fs) == nil && fs.Bsize > 0 {
		free := uint64(fs.Bavail) * uint64(fs.Bsize)
		t.Free = &free
		t.Capacity = uint64(fs.Blocks) * uint64(fs.Bsize)
	}
	return t
}

func (h *vmHost) storageReport(machines map[string]machine, roots map[string]string) (map[string]diskTarget, map[string]string) {
	targets := map[string]diskTarget{"": localTarget(h.root)}
	issues := map[string]string{}
	for label, path := range roots {
		targets[label] = localTarget(path)
	}
	for label, size := range h.peers {
		targets[label] = diskTarget{Online: true, Capacity: uint64(size) << 30}
	}
	for id, m := range machines {
		target, ok := targets[m.Storage]
		if !ok {
			offline := diskTarget{}
			if volumeName.MatchString(m.Storage) {
				offline.Capacity = uint64(m.Disk) << 30
			}
			targets[m.Storage] = offline
		}
		switch {
		case !target.Online:
			issues[id] = "Offline. Reconnect the original disk."
		case volumeName.MatchString(m.Storage):
			if h.peers[m.Storage] != m.Disk {
				issues[id] = "Connected disk size does not match."
			}
		case m.Storage != "":
			root := roots[m.Storage]
			key, err := volumeKey(root, false)
			if err != nil || key != m.Volume {
				issues[id] = "Volume identity mismatch. Reconnect the original drive."
				continue
			}
			if !validDisk(filepath.Join(root, id+".raw"), m.Disk) {
				issues[id] = "Disk missing or size changed."
			}
		default:
			if !validDisk(filepath.Join(h.root, id, "disk.raw"), m.Disk) {
				issues[id] = "Internal disk missing or size changed."
			}
		}
	}
	return targets, issues
}

func validDisk(path string, size int) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() == int64(size)<<30
}
