package guestmod

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestModulesStayUnavailableWithoutSocketOrMedia(t *testing.T) {
	dir := t.TempDir()
	list := List(dir, nil)
	if len(list) != 2 || list[0].Available || list[1].Available {
		t.Fatalf("modules should start unavailable: %+v", list)
	}
	if _, err := Start(dir, "droidmony", nil); err == nil {
		t.Fatal("droidmony should refuse without firmware")
	}
}

func TestModuleAnswersOnSocket(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "modules"), 0o700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "modules", "appine.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var req map[string]string
			_ = json.NewDecoder(conn).Decode(&req)
			_ = json.NewEncoder(conn).Encode(map[string]string{"result": "ok"})
			conn.Close()
		}
	}()
	var appine Info
	for _, info := range List(dir, nil) {
		if info.ID == "appine" {
			appine = info
		}
	}
	if !appine.Available {
		t.Fatalf("appine should be available: %s", appine.Detail)
	}
}
