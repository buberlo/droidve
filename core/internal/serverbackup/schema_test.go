package serverbackup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

func TestIncompatibleRestore(t *testing.T) {
	pub, _, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, state, guest string }{
		{"controller", `{"future_policy":true}`, "{}"},
		{"token", `{"api_tokens":{"reader":{"name":"demo","future_scope":"read"}}}`, "{}"},
		{"guest", "{}", `{"future_network":true}`},
		{"trailing", "{} {}", "{}"},
		{"null", "{}", "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			home := filepath.Join(base, "home")
			for name, value := range map[string]string{"files/controller/state.json": tc.state, "files/agent/instances/vm-test/config.json": tc.guest} {
				path := filepath.Join(home, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := Settings{Password: "offline fixture password", Recipient: pub, SourceConfirmed: true}
			archive := filepath.Join(base, "host.dve")
			if err := Export(home, archive, "future", cfg); err != nil {
				t.Fatal(err)
			}
			for _, handover := range []bool{true, false} {
				cfg.SourceConfirmed = handover
				dest := filepath.Join(base, "restore")
				if _, err := Restore(archive, dest, cfg, 1<<20); !errors.Is(err, ErrIncompatibleSettings) {
					t.Fatalf("handover=%v error=%v", handover, err)
				}
				if _, err := os.Lstat(dest); !os.IsNotExist(err) {
					t.Fatal("published incomplete settings")
				}
				if paths, err := filepath.Glob(filepath.Join(base, ".restore-host-*")); err != nil || len(paths) != 0 {
					t.Fatal("staging data left behind")
				}
			}
		})
	}
}

func TestWorkerIdentityCompatibility(t *testing.T) {
	home := t.TempDir()
	const identity = "files/agent/agent_state.json"
	for name, body := range map[string]string{identity: `{"future_grant":"local"}`, "files/controller/state.json": "{}"} {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pub, _, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Settings{Password: "offline fixture password", Recipient: pub, SourceConfirmed: true}
	base := t.TempDir()
	archive := filepath.Join(base, "backup")
	if err := Export(home, archive, "future", cfg); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(base, "restore")
	if _, err := Restore(archive, dest, cfg, 1<<20); !errors.Is(err, ErrIncompatibleSettings) {
		t.Fatal("unexpected transfer result", err)
	}
	cfg.SourceConfirmed = false
	if _, err := Restore(archive, dest, cfg, 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dest, identity)); !os.IsNotExist(err) {
		t.Fatal("worker identity retained after loss")
	}
}
