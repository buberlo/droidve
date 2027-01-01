package controller

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStoragePeerHeartbeat(t *testing.T) {
	for _, responsive := range []bool{false, true} {
		finished := make(chan error, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				finished <- err
				return
			}
			defer ws.Close()
			stop := monitorStoragePeer(ws, 100*time.Millisecond)
			defer stop()
			kind, payload, err := ws.ReadMessage()
			if err == nil && (kind != websocket.BinaryMessage || string(payload) != "disk") {
				t.Error("unexpected NBD payload")
			}
			finished <- err
		}))
		defer server.Close()
		client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		if responsive {
			// ReadMessage handles ping/pong even before any disk data arrives.
			go client.ReadMessage()
			time.Sleep(650 * time.Millisecond)
			if err = client.WriteMessage(websocket.BinaryMessage, []byte("disk")); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case err := <-finished:
			if responsive && err != nil {
				t.Fatal(err)
			}
			if !responsive && (err == nil || !strings.Contains(err.Error(), "timeout")) {
				t.Fatalf("expected timeout, got %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("unresponsive peer remained attached")
		}
	}
}

func TestStoragePeerDropClosesPendingNBD(t *testing.T) {
	root, err := os.MkdirTemp("", "dve")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	if runtime.GOOS == "android" {
		root = "@" + filepath.Base(root)
	}
	h := vmHost{root: root, peers: map[string]int{}}
	label := "USB-0123456789abcdef0123456789abcdef"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{label}", h.bridge)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	header := http.Header{"X-Droidve": {"1"}, "X-Disk-Gib": {"1"}}
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/"+label, header)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	disk, err := net.DialTimeout("unix", h.bridgePath(label), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, msg, err := ws.ReadMessage(); err != nil || string(msg) != "connect" {
		t.Fatal("handshake", err)
	}
	disk.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err = disk.Write([]byte("write")); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := ws.ReadMessage(); err != nil || string(msg) != "write" {
		t.Fatal("request", err)
	}
	ws.Close()
	if n, err := disk.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatalf("expected EOF on pending write, got %d %v", n, err)
	}
}
