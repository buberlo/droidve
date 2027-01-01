package serverbackup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/store"
	"github.com/buberlo/droidve/internal/vault"
)

func TestOfflineRevocation(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "source")
	open := func(home string) *store.Store {
		t.Helper()
		db, err := store.Open(filepath.Join(home, "files/controller"))
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := open(src)
	const admin = "synthetic administrator only"
	_, _, err := db.EnsureAdminPassword(admin)
	check(err)
	session, err := db.CreateSession("admin", time.Hour)
	check(err)
	token, key, err := db.CreateAPIToken("demo")
	check(err)
	cert := "files/controller/certs/fixture"
	check(os.MkdirAll(filepath.Dir(filepath.Join(src, cert)), 0700))
	check(os.WriteFile(filepath.Join(src, cert), []byte("identity"), 0600))
	pub, kit, err := vault.Kit()
	check(err)
	cfg := Settings{SourceConfirmed: true, Recipient: pub, Password: "synthetic transfer password"}
	old := filepath.Join(base, "before.dve")
	check(Export(src, old, "test", cfg))
	check(db.DeleteSession(session))
	ok, err := db.RevokeAPIToken(token.ID)
	check(err)
	if !ok {
		t.Fatal("missing token")
	}
	fresh := filepath.Join(base, "after.dve")
	check(Export(src, fresh, "test", cfg))
	for _, tc := range []struct {
		name, archive               string
		reset, loss, useKit, grants bool
	}{
		{"old-snapshot", old, false, false, false, true},
		{"fresh-handover", fresh, false, false, false, false},
		{"reset-password", old, true, false, false, false},
		{"reset-kit", old, true, false, true, false},
		{"device-loss", old, false, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode := cfg
			mode.ResetSessionsAndTokens = tc.reset
			mode.SourceConfirmed = !tc.loss
			if tc.useKit {
				mode.Password = kit
				mode.Kit = true
			}
			dest := filepath.Join(base, tc.name)
			if _, err := Restore(tc.archive, dest, mode, 8<<20); err != nil {
				t.Fatal(err)
			}
			restored := open(dest)
			_, s := restored.ValidateSession(session)
			_, k := restored.ValidateAPIToken(key)
			c, err := os.ReadFile(filepath.Join(dest, cert))
			if s != tc.grants || k != tc.grants || restored.VerifyAdminPassword(admin) == tc.loss ||
				(!tc.loss && (err != nil || string(c) != "identity")) || (tc.loss && !os.IsNotExist(err)) {
				t.Fatal("access policy mismatch")
			}
			t.Logf("Old session accepted: %t / old API token accepted: %t / identity kept: %t", s, k, !tc.loss)
		})
	}
}
