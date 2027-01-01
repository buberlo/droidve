package runtime

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type Desktop struct {
	extras                  string
	mu                      sync.Mutex
	input, video            *net.UnixConn
	frameMu, encodeMu       sync.Mutex
	pending, staging, spare []byte
	stride                  int
	jpg                     []byte
	seq                     uint32
	closed                  bool
}

var desktopApps = []string{"notepad", "dillo", "terminal"}
var desktops sync.Map

func openDesktop(id, dir, extras string) (func(), error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	listen := func(n, name string) (*net.UnixListener, error) {
		p := filepath.Join(dir, name+".sock")
		os.Remove(p)
		return net.ListenUnix(n, &net.UnixAddr{Name: p, Net: n})
	}
	video, e := listen("unixpacket", "display")
	if e != nil {
		return nil, e
	}
	input, e := listen("unix", "input")
	if e != nil {
		video.Close()
		return nil, e
	}
	d := &Desktop{extras: extras}
	desktops.Store(id, d)
	go func() {
		for {
			c, e := input.AcceptUnix()
			if e != nil {
				return
			}
			d.mu.Lock()
			if d.closed {
				d.mu.Unlock()
				c.Close()
				return
			}
			if d.input != nil {
				d.input.Close()
			}
			d.input = c
			d.mu.Unlock()
		}
	}()
	go func() {
		for {
			c, e := video.AcceptUnix()
			if e != nil {
				return
			}
			d.mu.Lock()
			if d.closed {
				d.mu.Unlock()
				c.Close()
				return
			}
			d.video = c
			d.mu.Unlock()
			for d.receive(c) == nil {
			}
			c.Close()
		}
	}()
	return func() {
		desktops.Delete(id)
		video.Close()
		input.Close()
		d.mu.Lock()
		defer d.mu.Unlock()
		d.closed = true
		if d.video != nil {
			d.video.Close()
		}
		if d.input != nil {
			d.input.Close()
		}
	}, nil
}

func (d *Desktop) receive(c *net.UnixConn) error {
	var h [28]byte
	control := make([]byte, unix.CmsgSpace(4))
	n, k, flags, _, e := c.ReadMsgUnix(h[:], control)
	if e != nil {
		return e
	}
	var files []*os.File
	msgs, e := unix.ParseSocketControlMessage(control[:k])
	if e != nil {
		return e
	}
	for _, msg := range msgs {
		fds, err := unix.ParseUnixRights(&msg)
		if err != nil {
			return err
		}
		for _, fd := range fds {
			f := os.NewFile(uintptr(fd), "display")
			defer f.Close()
			files = append(files, f)
		}
	}
	u := func(i int) int { return int(binary.LittleEndian.Uint32(h[i*4:])) }
	if u(0) == 0x44425853 && n == 16 {
		binary.LittleEndian.PutUint32(h[8:], 1)
		binary.LittleEndian.PutUint32(h[12:], 0)
		_, e = c.Write(h[:16])
		return e
	}
	if flags&(unix.MSG_CTRUNC|unix.MSG_TRUNC) != 0 || n != 28 || u(0) != 0x44425846 || len(files) != 1 || u(2) != 1280 || u(3) != 720 || u(4) < 5120 || u(4) > 8192 || u(5) != 5 || u(6) != 720*u(4) {
		return fmt.Errorf("invalid UML display frame")
	}
	// Copy before ACK because the guest can immediately reuse its buffer.
	// Only the display reader touches staging.
	if d.staging == nil {
		d.frameMu.Lock()
		d.staging, d.spare = d.spare, nil
		d.frameMu.Unlock()
	}
	if cap(d.staging) < u(6) {
		d.staging = make([]byte, u(6))
	}
	d.staging = d.staging[:u(6)]
	if _, e = files[0].ReadAt(d.staging, 0); e != nil {
		return e
	}
	d.frameMu.Lock()
	d.pending, d.staging = d.staging, d.pending
	d.stride = u(4)
	d.seq++
	if d.seq == 0 {
		d.seq = 1
	}
	d.frameMu.Unlock()
	_, e = c.Write(h[4:8])
	return e
}

// Coalesce unseen frames. Concurrent viewers share a single immutable JPEG.
func (d *Desktop) frame(seq uint32) (any, error) {
	d.encodeMu.Lock()
	defer d.encodeMu.Unlock()
	d.frameMu.Lock()
	current := d.seq
	pix, stride := d.pending, d.stride
	if current != seq {
		d.pending = nil
	}
	d.frameMu.Unlock()
	var data []byte
	if current != seq && pix != nil {
		img := &image.RGBA{Rect: image.Rect(0, 0, 1280, 720), Stride: stride, Pix: pix}
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+2], img.Pix[i+3] = img.Pix[i+2], img.Pix[i], 255
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 83}); err != nil {
			return nil, err
		}
		d.jpg = buf.Bytes()
		d.frameMu.Lock()
		d.spare = pix
		d.frameMu.Unlock()
	}
	if current != seq {
		data = d.jpg
	}
	return map[string]any{"seq": current, "image": data, "notepad": d.launchReady("notepad"), "dillo": d.launchReady("dillo"), "terminal": d.launchReady("terminal")}, nil
}

func (d *Desktop) launchReady(app string) bool {
	if d.extras == "" {
		return false
	}
	info, err := os.Lstat(filepath.Join(d.extras, "ready-"+app))
	return err == nil && info.Mode().IsRegular()
}

func LaunchDesktopApp(id, app string) (any, error) {
	value, ok := desktops.Load(id)
	if !ok {
		return nil, fmt.Errorf("desktop offline")
	}
	d := value.(*Desktop)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Contains(desktopApps, app) || d.closed || !d.launchReady(app) {
		return nil, fmt.Errorf("Desktop launcher unavailable")
	}
	if err := os.Mkdir(filepath.Join(d.extras, "launch-"+app), 0700); err != nil {
		return nil, fmt.Errorf("Desktop request pending or unavailable")
	}
	return true, nil
}

func DesktopRPC(id string, seq uint32, event []int32) (any, error) {
	value, ok := desktops.Load(id)
	if !ok {
		return nil, fmt.Errorf("desktop offline")
	}
	d := value.(*Desktop)
	if len(event) == 0 {
		return d.frame(seq)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(event) != 7 || d.input == nil || event[0] < 1 || event[0] > 3 || event[1] < 0 || event[1] > 2 || event[2] != 0 || event[3] < 0 || event[3] >= 1280 || event[4] < 0 || event[4] >= 720 || event[0] == 2 && event[3] >= 248 {
		return nil, fmt.Errorf("invalid desktop input or disconnected")
	}
	d.input.SetWriteDeadline(time.Now().Add(time.Second))
	return true, binary.Write(d.input, binary.BigEndian, event)
}
