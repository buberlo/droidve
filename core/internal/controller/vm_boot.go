package controller

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"time"
)

// QEMU starts with -S. No installer CPU runs until KVM is confirmed and the
// one-shot setup flag has been cleared. Never undo that commit after cont.
func awaitBoot(dir string, m machine, exited <-chan struct{}) error {
	deadline := time.Now().Add(10 * time.Second)
	path := filepath.Join(dir, "monitor")
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("unix", path, 250*time.Millisecond)
		if err == nil {
			defer c.Close()
			c.SetDeadline(deadline)
			return releaseBoot(c, dir, m)
		}
		select {
		case <-exited:
			return fmt.Errorf("QEMU exited before boot. Check qemu.log")
		case <-time.After(50 * time.Millisecond):
		}
	}
	return fmt.Errorf("QEMU monitor unavailable before boot")
}

func releaseBoot(c net.Conn, dir string, m machine) error {
	dec, enc := json.NewDecoder(c), json.NewEncoder(c)
	var greeting map[string]any
	if dec.Decode(&greeting) != nil || greeting["QMP"] == nil {
		return fmt.Errorf("missing QMP greeting")
	}
	for _, cmd := range []string{"qmp_capabilities", "query-kvm", "query-status", "cont"} {
		if cmd == "cont" && m.Auto {
			m.Auto = false
			m.ISO = ""
			if err := saveVM(dir, m); err != nil {
				return err
			}
		}
		if err := enc.Encode(map[string]string{"execute": cmd, "id": cmd}); err != nil {
			return err
		}
		for {
			var msg struct {
				ID     string
				Event  string
				Result json.RawMessage `json:"return"`
				Error  json.RawMessage
			}
			if err := dec.Decode(&msg); err != nil {
				return err
			}
			if msg.Event != "" {
				continue
			}
			if msg.ID != cmd || msg.Error != nil || msg.Result == nil {
				return fmt.Errorf("QEMU did not confirm %s", cmd)
			}
			var state struct {
				Present, Enabled, Running bool
				Status                    string
			}
			if json.Unmarshal(msg.Result, &state) != nil {
				return fmt.Errorf("invalid QMP response")
			}
			if cmd == "query-kvm" && (!state.Present || !state.Enabled) {
				return fmt.Errorf("hardware acceleration not active")
			}
			if cmd == "query-status" && (state.Running || state.Status != "prelaunch") {
				return fmt.Errorf("VM is not paused before boot")
			}
			break
		}
	}
	return nil
}
