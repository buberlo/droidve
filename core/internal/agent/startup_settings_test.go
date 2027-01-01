package agent_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/agent"
	"github.com/buberlo/droidve/internal/store"
)

func TestStartupSettings(t *testing.T) {
	for _, tc := range []struct {
		name, file, body string
		valid            bool
	}{
		{"token", "state.json", `{"api_tokens":{"reader":{"future_scope":"read"}}}`, false},
		{"identity", "agent_state.json", `{"node_id":"lab","future_grant":"local"}`, false},
		{"autostart", "instances/vm-test/config.json", `{"id":"vm-test","future_policy":true}`, true},
		{"legacy", "instances/vm-test/config.json", `{"id":"vm-test"}`, true},
		{"null", "state.json", "null", false},
		{"empty", "agent_state.json", "{}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			if tc.file == "state.json" {
				_, err = store.Open(dir)
			} else {
				var worker *agent.Agent
				worker, err = agent.New(agent.Config{DataDir: dir})
				if err == nil && tc.name == "autostart" {
					if info, ok := worker.Adapter().Get("vm-test"); !ok || !info.SettingsBlocked {
						t.Fatal("unprotected guest")
					}
				}
			}
			if (err == nil) != tc.valid {
				t.Fatalf("expected valid=%t, got %v", tc.valid, err)
			}
			if b, e := os.ReadFile(path); e != nil || string(b) != tc.body {
				t.Fatal("settings changed")
			}
		})
	}
}
