package controller

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// A storage peer exports one disk, never a directory, over the authenticated
// controller connection. Only one QEMU connection may use it at a time.
var volumeName = regexp.MustCompile("^(SMB|NFS|iSCSI|USB)-[a-f0-9]{32}$")

func (h *vmHost) bridgePath(label string) string {
	return filepath.Join(h.root, label)
}

// A half-open TCP connection may accept small writes while the peer is gone.
// Use WebSocket control frames so the check also works on an idle NBD stream.
func monitorStoragePeer(ws *websocket.Conn, interval time.Duration) func() {
	done := make(chan struct{})
	renew := func(string) error { return ws.SetReadDeadline(time.Now().Add(3 * interval)) }
	_ = renew("")
	ws.SetPongHandler(renew)
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(interval)) != nil {
					ws.Close()
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

func (h *vmHost) bridge(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("label")
	size, err := strconv.Atoi(r.Header.Get("X-Disk-GiB"))
	if err != nil || size < 1 || size > 256 || !volumeName.MatchString(name) || r.Header.Get("X-DroidVE") != "1" || r.Header.Get("Origin") != "" {
		writeError(w, 400, "Invalid storage peer")
		return
	}
	h.Lock()
	if h.peers[name] != 0 {
		h.Unlock()
		writeError(w, 409, "Disk already exported")
		return
	}
	addr := h.bridgePath(name)
	os.Remove(addr)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: addr, Net: "unix"})
	if err != nil {
		h.Unlock()
		writeError(w, 500, err.Error())
		return
	}
	h.peers[name] = size
	h.Unlock()
	defer h.disconnectPeer(name, l)
	up := websocket.Upgrader{}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)
	stopMonitor := monitorStoragePeer(ws, 10*time.Second)
	defer stopMonitor()
	// Hand over one QEMU client to the peer. The peer sends no data before
	// this notification. Detect disconnects even while waiting for the VM.
	ready := make(chan net.Conn, 1)
	peerGone := make(chan struct{})
	defer close(peerGone)
	go func() {
		c, err := l.Accept()
		if err != nil {
			ws.Close()
			return
		}
		defer c.Close()
		// The sender can be blocked reading the next NBD command while the
		// guest waits for a reply. A WebSocket read failure must unblock both.
		go func() {
			<-peerGone
			c.Close()
		}()
		if ws.WriteMessage(websocket.TextMessage, []byte("connect")) != nil {
			ws.Close()
			return
		}
		ready <- c
		defer ws.Close()
		defer func() {
			_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
		}()
		b := make([]byte, 128<<10)
		for {
			n, err := c.Read(b)
			if n > 0 {
				ws.SetWriteDeadline(time.Now().Add(30 * time.Second))
				if ws.WriteMessage(websocket.BinaryMessage, b[:n]) != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	var c net.Conn
	for {
		kind, src, err := ws.NextReader()
		if err != nil || kind != websocket.BinaryMessage {
			return
		}
		if c == nil {
			select {
			case c = <-ready:
			case <-time.After(time.Second):
				return
			}
		}
		c.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err = io.Copy(c, src); err != nil {
			return
		}
	}
}

func (h *vmHost) reservePeer(dir string, m machine) error {
	h.Lock()
	defer h.Unlock()
	if m.Auto {
		return fmt.Errorf("unattended partitioning is disabled on external exports")
	}
	if h.peers[m.Storage] != m.Disk {
		return fmt.Errorf("storage unavailable or size does not match")
	}
	entries, err := os.ReadDir(h.root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if other, err := h.read(entry.Name()); err == nil && other.Storage == m.Storage {
			return fmt.Errorf("disk already assigned to %s", other.Name)
		}
	}
	return saveVM(dir, m)
}

func (h *vmHost) drive(id string, m *machine) (string, error) {
	opts := ",format=raw,werror=stop,rerror=stop"
	if volumeName.MatchString(m.Storage) {
		if h.peers[m.Storage] != m.Disk {
			return "", fmt.Errorf("connect the original storage peer")
		}
		return "file.driver=nbd,file.server.type=unix,file.server.path=" + h.bridgePath(m.Storage) + ",file.reconnect-delay=15" + opts, nil
	}
	p, err := h.diskPath(id, m, false)
	if err != nil {
		return "", err
	}
	return "file=" + strings.ReplaceAll(p, ",", ",,") + opts, nil
}

func (h *vmHost) disconnectPeer(name string, l *net.UnixListener) {
	h.Lock()
	defer h.Unlock()
	l.Close()
	delete(h.peers, name)
	for id, proc := range h.procs {
		if m, err := h.read(id); err == nil && m.Storage == name {
			if h.control(id, m, "pause") != nil {
				h.errors[id] = "Storage disconnected. Pause not confirmed. Reconnect the original disk and check the console."
				// NBD may hold QMP stop until its 15 s reconnect interval ends.
				// Retry only for the same process, while the disk is still absent.
				// Never hold the controller lock during that interval.
				time.AfterFunc(16*time.Second, func() {
					h.Lock()
					defer h.Unlock()
					if h.procs[id] != proc || h.peers[name] != 0 || h.paused[id] {
						return
					}
					if h.control(id, m, "pause") == nil {
						h.errors[id] = "Storage disconnected. Verify the original volume before resuming."
					}
				})
				continue
			}
			h.errors[id] = "Storage disconnected. Verify the original volume before resuming."
		}
	}
}
