package runtime

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUMLDesktop(t *testing.T) {
	dir, e := os.MkdirTemp("", "dve")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	closeScreen, e := openDesktop("lab", dir, "")
	if errors.Is(e, unix.EPROTONOSUPPORT) {
		t.Skip("requires Unix SEQPACKET support")
	}
	if e != nil {
		t.Fatal(e)
	}
	defer closeScreen()
	connect := func(proto, name string) *net.UnixConn {
		c, e := net.DialUnix(proto, nil, &net.UnixAddr{Name: filepath.Join(dir, name+".sock"), Net: proto})
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		return c
	}
	display := connect("unixpacket", "display")
	defer display.Close()
	f, e := os.CreateTemp(dir, "frame")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = f.Truncate(1280 * 720 * 4); e != nil {
		t.Fatal(e)
	}
	var h bytes.Buffer
	binary.Write(&h, binary.LittleEndian, []uint32{0x44425846, 17, 1280, 720, 5120, 5, 5120 * 720})
	if _, _, e = display.WriteMsgUnix(h.Bytes(), unix.UnixRights(int(f.Fd())), nil); e != nil {
		t.Fatal(e)
	}
	var ack uint32
	if e = binary.Read(display, binary.LittleEndian, &ack); e != nil || ack != 17 {
		t.Fatal(ack, e)
	}
	value, _ := desktops.Load("lab")
	screen := value.(*Desktop)
	screen.encodeMu.Lock()
	idle := screen.jpg == nil
	screen.encodeMu.Unlock()
	if !idle {
		t.Fatal("encoded an unseen frame")
	}
	input := connect("unix", "input")
	defer input.Close()
	limit := time.Now().Add(3 * time.Second)
	for {
		data, e := DesktopRPC("lab", 0, nil)
		if e != nil {
			t.Fatal(e)
		}
		frame := data.(map[string]any)["image"].([]byte)
		if len(frame) > 0 {
			cfg, e := jpeg.DecodeConfig(bytes.NewReader(frame))
			if e != nil || cfg.Width != 1280 || cfg.Height != 720 {
				t.Fatal(cfg, e)
			}
			break
		}
		if time.Now().After(limit) {
			t.Fatal("no frame")
		}
		time.Sleep(10 * time.Millisecond)
	}
	same, err := DesktopRPC("lab", 1, nil)
	if err != nil || len(same.(map[string]any)["image"].([]byte)) != 0 {
		t.Fatal("resent unchanged frame")
	}
	if _, e = DesktopRPC("lab", 0, []int32{1, 0, 0, 1280, 10, 0, 0}); e == nil {
		t.Fatal("accepted out of bounds input")
	}
	if _, e = DesktopRPC("lab", 0, []int32{2, 0, 0, 28, 0, 0, 0}); e != nil {
		t.Fatal(e)
	}
	var packet [28]byte
	if _, e = io.ReadFull(input, packet[:]); e != nil || binary.BigEndian.Uint32(packet[12:]) != 28 {
		t.Fatal(e)
	}
}

// Exercise cache sharing even on hosts without Unix SEQPACKET support.
func TestDesktopConcurrentViewers(t *testing.T) {
	d := &Desktop{pending: make([]byte, 5120*720), stride: 5120, seq: 42}
	results := make(chan []byte, 8)
	for range 8 {
		go func() {
			v, err := d.frame(0)
			if err != nil {
				t.Error(err)
				results <- nil
				return
			}
			results <- v.(map[string]any)["image"].([]byte)
		}()
	}
	first := <-results
	if len(first) == 0 {
		t.Fatal("missing initial frame")
	}
	for range 7 {
		next := <-results
		if len(next) != len(first) || &next[0] != &first[0] {
			t.Fatal("viewers did not share the encoded frame")
		}
	}
}

func TestNotepadRequest(t *testing.T) {
	const id = "wine-launch-test"
	d := new(Desktop)
	desktops.Store(id, d)
	defer desktops.Delete(id)
	if _, err := LaunchDesktopApp(id, "notepad"); err == nil {
		t.Fatal("accepted launch without Wine")
	}
	d.extras = t.TempDir()
	ready := filepath.Join(d.extras, "ready-notepad")
	if err := os.Symlink("/dev/null", ready); err != nil {
		t.Fatal(err)
	}
	if d.launchReady("notepad") {
		t.Fatal("accepted symbolic link")
	}
	if err := os.Remove(ready); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ready, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LaunchDesktopApp(id, "notepad"); err != nil {
		t.Fatal(err)
	}
	if _, err := LaunchDesktopApp(id, "notepad"); err == nil {
		t.Fatal("queued duplicate launch")
	}
}

func TestDesktopLaunchAllowlist(t *testing.T) {
	const id = "linux-launch-test"
	d := &Desktop{extras: t.TempDir()}
	desktops.Store(id, d)
	defer desktops.Delete(id)
	for _, app := range []string{"terminal", "dillo", "shell", "dillo --help"} {
		if err := os.WriteFile(filepath.Join(d.extras, "ready-"+app), nil, 0600); err != nil {
			t.Fatal(err)
		}
		_, err := LaunchDesktopApp(id, app)
		if (err == nil) != (app == "terminal" || app == "dillo") {
			t.Fatalf("unexpected result for %q: %v", app, err)
		}
	}
}
