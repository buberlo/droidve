package controller

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Local engines belong to the controller's own worker, never the first remote node.
type nativeGuest struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Console  string `json:"console,omitempty"`
	Progress *int   `json:"progress,omitempty"`
}

func nativeInventory(dir string, now time.Time) (string, []nativeGuest) {
	var worker struct {
		ID string `json:"node_id"`
	}
	var guests []nativeGuest
	if dir == "" {
		return "", guests
	}
	if b, e := os.ReadFile(filepath.Join(dir, "agent", "agent_state.json")); e == nil {
		json.Unmarshal(b, &worker)
	}
	for _, g := range []struct{ id, name, home, marker string }{
		{"windows", "Windows 11", "windows", "rootfs/Windows/System32/ntdll.dll"},
		{"ios", "iOS", "apple", "root/sbin/launchd"},
		{"ipados", "iPadOS", "apple/pad", "root/sbin/launchd"},
		{"macos", "macOS", "apple/mac", "root/sbin/launchd"},
		{"watchos", "watchOS", "apple/watch", "root/sbin/launchd"},
		{"tvos", "tvOS", "apple/tv", "root/sbin/launchd"},
	} {
		home := filepath.Join(dir, g.home)
		status := ""
		var progress *int
		var console string
		if g.id != "windows" {
			parts, _ := filepath.Glob(filepath.Join(home, "firmware", "*.part"))
			if len(parts) > 0 {
				status = "Paused"
			}
		}
		if st, e := os.Stat(filepath.Join(home, g.marker)); e == nil && st.Mode().IsRegular() {
			status = "Ready"
		}
		// A cached Android process or leftover socket alone does not establish a running guest.
		pulse := filepath.Join(dir, "module-"+g.id)
		if st, e := os.Stat(pulse); e == nil && st.Mode().IsRegular() && st.Size() < 32 && !st.ModTime().After(now) && now.Sub(st.ModTime()) < 20*time.Second {
			b, _ := os.ReadFile(pulse)
			phase, value, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
			switch phase {
			case "Running":
				if status == "Ready" {
					status = "Running"
					if value == "shared" || value == "connected" {
						console = value
					}
				}
			case "Installing", "Downloading", "Verifying":
				status = phase
				if n, err := strconv.Atoi(value); err == nil && n >= 0 && n <= 100 {
					progress = &n
				}
			}
		}
		if status != "" {
			guests = append(guests, nativeGuest{ID: g.id, Name: g.name, Status: status, Progress: progress, Console: console})
		}
	}
	return worker.ID, guests
}
