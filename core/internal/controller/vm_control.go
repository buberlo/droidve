package controller

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"time"
)

// Expose a fixed set of lifecycle commands, never arbitrary monitor input.
func (h *vmHost) control(id string, m machine, action string) error {
	command := map[string]string{"shutdown": "system_powerdown", "pause": "stop", "resume": "cont", "reset": "system_reset"}[action]
	if command == "" || h.procs[id] == nil {
		return fmt.Errorf("no running machine")
	}
	if action == "resume" {
		if _, err := h.drive(id, &m); err != nil {
			return err
		}
	}
	conn, err := net.DialTimeout("unix", filepath.Join(h.root, id, "monitor"), time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	var greeting map[string]any
	if err = dec.Decode(&greeting); err != nil || greeting["QMP"] == nil {
		return fmt.Errorf("invalid QMP greeting")
	}
	commands := []string{"qmp_capabilities", command}
	if action == "pause" || action == "resume" {
		commands = append(commands, "query-status")
	}
	for _, cmd := range commands {
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		if err = enc.Encode(map[string]string{"execute": cmd}); err != nil {
			return err
		}
		for {
			var reply map[string]any
			if err = dec.Decode(&reply); err != nil {
				return err
			}
			if e := reply["error"]; e != nil {
				return fmt.Errorf("QEMU rejected %s: %v", cmd, e)
			}
			if result, ok := reply["return"]; ok {
				if cmd == "query-status" {
					status, _ := result.(map[string]any)
					running, known := status["running"].(bool)
					if !known || running != (action == "resume") {
						if action == "resume" && volumeName.MatchString(m.Storage) {
							return fmt.Errorf("VM still paused. Check the original disk connection, wait for QEMU to reconnect, then retry Resume")
						}
						return fmt.Errorf("QEMU did not confirm %s", action)
					}
				}
				break
			}
		}
	}
	if action == "resume" {
		delete(h.errors, id)
	}
	h.paused[id] = action == "pause" || (h.paused[id] && action != "resume")
	return nil
}
