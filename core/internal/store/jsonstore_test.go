package store

import (
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestStorePersistenceAndAuth(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	genPass, generated, err := st.EnsureAdminPassword("")
	if err != nil || !generated || len(genPass) < 16 {
		t.Fatalf("EnsureAdminPassword generate: pass=%q generated=%v err=%v", genPass, generated, err)
	}
	if !st.VerifyAdminPassword(genPass) {
		t.Fatalf("expected generated password to verify")
	}

	sessTok, err := st.CreateSession("admin", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if u, ok := st.ValidateSession(sessTok); !ok || u != "admin" {
		t.Fatalf("ValidateSession failed: %q %v", u, ok)
	}

	code, ptok, _, err := st.CreatePairingTicket(5*time.Minute, false)
	if err != nil || len(code) != 6 || ptok == "" {
		t.Fatalf("CreatePairingTicket: %q %q %v", code, ptok, err)
	}
	if _, ok, _ := st.ConsumePairingTicket(code, ptok); !ok {
		t.Fatalf("expected pairing ticket consume to succeed")
	}
	if _, ok, _ := st.ConsumePairingTicket(code, ptok); ok {
		t.Fatalf("expected pairing ticket replay to be rejected")
	}

	node, rawNodeTok, err := st.RegisterNode(protocol.JoinRequest{NodeName: "pixel-9", OS: "linux", Arch: "arm64"}, true)
	if err != nil {
		t.Fatalf("RegisterNode: %v", err)
	}

	// Reopen store from disk and verify persistence
	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if !st2.VerifyAdminPassword(genPass) {
		t.Fatalf("password hash did not persist")
	}
	if _, ok := st2.AuthenticateNode(node.ID, rawNodeTok); !ok {
		t.Fatalf("node token did not persist")
	}
	if got, ok := st2.GetNode(node.ID); !ok || got.Online {
		t.Fatalf("reopened node should exist and start offline, got %+v ok=%v", got, ok)
	}
}
