package controller

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeInventory(t *testing.T) {
	dir := t.TempDir()
	put := func(path, value string) {
		f := filepath.Join(dir, path)
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put("agent/agent_state.json", `{"node_id":"tablet","node_token":"private"}`)
	put("apple/pad/root/sbin/launchd", "binary")
	put("module-ipados", "Running")
	put("module-ios", "Downloading 35")
	put("module-windows", "Running")
	id, guests := nativeInventory(dir, time.Now().Add(time.Second))
	if id != "tablet" || len(guests) != 2 || guests[0].Status != "Downloading" || guests[0].Progress == nil || *guests[0].Progress != 35 || guests[1].Status != "Running" {
		t.Fatal(id, guests)
	}
	for _, value := range []string{"shared", "connected", "other", ""} {
		put("module-ipados", "Running "+value)
		_, guests = nativeInventory(dir, time.Now().Add(time.Second))
		want := value
		if want == "other" {
			want = ""
		}
		if len(guests) != 2 || guests[1].Console != want {
			t.Fatal(value, guests)
		}
	}
	put("module-ipados", "Running shared")
	_, guests = nativeInventory(dir, time.Now().Add(time.Minute))
	if len(guests) != 1 || guests[0].Console != "" || guests[0].Status != "Ready" {
		t.Fatal("Stale share", guests)
	}
	put("module-ipados", "Installing 85")
	_, guests = nativeInventory(dir, time.Now().Add(time.Second))
	if len(guests) != 2 || guests[1].Status != "Installing" || guests[1].Progress == nil || *guests[1].Progress != 85 {
		t.Fatal(guests)
	}
	_, guests = nativeInventory(dir, time.Now().Add(time.Minute))
	if len(guests) != 1 || guests[0].Status != "Ready" || guests[0].ID != "ipados" {
		t.Fatal(guests)
	}
}

func TestWindowsSetupPhases(t *testing.T) {
	dir := t.TempDir()
	for _, phase := range []string{"Downloading", "Verifying", "Installing"} {
		if err := os.WriteFile(filepath.Join(dir, "module-windows"), []byte(phase+" 47"), 0600); err != nil {
			t.Fatal(err)
		}
		_, guests := nativeInventory(dir, time.Now().Add(time.Second))
		if len(guests) != 1 || guests[0].ID != "windows" || guests[0].Status != phase || guests[0].Progress == nil || *guests[0].Progress != 47 {
			t.Fatal(phase, guests)
		}
	}
	_, guests := nativeInventory(dir, time.Now().Add(time.Minute))
	if len(guests) != 0 {
		t.Fatal("expired installer heartbeat", guests)
	}
}
