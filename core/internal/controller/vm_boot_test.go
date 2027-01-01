package controller

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsBootCommit(t *testing.T) {
	for _, mode := range []string{"no-kvm", "wrong-state", "save-error", "lost-cont", "success"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			m := machine{Auto: true, Windows: "11", Arch: "aarch64", ISO: "setup.iso"}
			if err := saveVM(dir, m); err != nil {
				t.Fatal(err)
			}
			if mode == "save-error" {
				if err := os.Mkdir(filepath.Join(dir, "vm.tmp"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			a, b := net.Pipe()
			defer b.Close()
			a.SetDeadline(time.Now().Add(2 * time.Second))
			b.SetDeadline(time.Now().Add(2 * time.Second))
			result := make(chan error, 1)
			go func() { result <- releaseBoot(a, dir, m); a.Close() }()
			enc, dec := json.NewEncoder(b), json.NewDecoder(b)
			enc.Encode(map[string]any{"QMP": map[string]string{}})
			continued := false
			for {
				var req map[string]string
				if dec.Decode(&req) != nil {
					break
				}
				reply := map[string]any{}
				switch req["execute"] {
				case "query-kvm":
					reply["present"] = true
					reply["enabled"] = mode != "no-kvm"
				case "query-status":
					reply["status"] = "prelaunch"
					if mode == "wrong-state" {
						reply["status"] = "running"
					}
				case "cont":
					continued = true
					if mode == "lost-cont" {
						b.Close()
						continue
					}
					enc.Encode(map[string]string{"event": "RESUME"})
				}
				enc.Encode(map[string]any{"return": reply, "id": req["id"]})
			}
			if err := <-result; (err == nil) != (mode == "success") {
				t.Fatalf("unexpected result %v", err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "vm.json"))
			var saved machine
			if err != nil || json.Unmarshal(data, &saved) != nil {
				t.Fatal("missing configuration")
			}
			expected := mode == "success" || mode == "lost-cont"
			if continued != expected || saved.Auto == expected || (saved.ISO == "") != expected {
				t.Fatalf("continued %v config %+v", continued, saved)
			}
		})
	}
}
