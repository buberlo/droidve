package controller

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPauseConfirmation(t *testing.T) {
	for _, running := range []bool{false, true} {
		root, err := os.MkdirTemp("", "dveqmp")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(root)
		if err = os.Mkdir(filepath.Join(root, "test"), 0700); err != nil {
			t.Fatal(err)
		}
		// The Android shell can bind abstract sockets but cannot create
		// socket files under /data/local/tmp. The app uses its private dir.
		if runtime.GOOS == "android" {
			root = "@" + filepath.Base(root)
		}
		listener, err := net.Listen("unix", filepath.Join(root, "test", "monitor"))
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		done := make(chan bool, 1)
		go func() {
			c, err := listener.Accept()
			if err != nil {
				done <- false
				return
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(4 * time.Second))
			enc, dec := json.NewEncoder(c), json.NewDecoder(c)
			enc.Encode(map[string]any{"QMP": map[string]any{}})
			for _, cmd := range []string{"qmp_capabilities", "stop", "query-status"} {
				var req map[string]string
				if dec.Decode(&req) != nil || req["execute"] != cmd {
					done <- false
					return
				}
				if cmd == "stop" {
					enc.Encode(map[string]string{"event": "STOP"})
				}
				enc.Encode(map[string]any{"return": map[string]bool{"running": running}})
			}
			done <- true
		}()
		h := vmHost{root: root, procs: map[string]*exec.Cmd{"test": {}}, paused: map[string]bool{}, errors: map[string]string{}}
		if !h.pauseMissingVolume("test", machine{}, &exec.Cmd{}) || len(h.errors) != 0 {
			t.Fatal("stale process watcher affected replacement")
		}
		h.pauseMissingVolume("test", machine{}, h.procs["test"])
		if h.paused["test"] == running || !<-done || strings.Contains(h.errors["test"], "not confirmed") != running {
			t.Fatalf("running=%v paused=%v err=%v", running, h.paused, h.errors["test"])
		}
	}
}
