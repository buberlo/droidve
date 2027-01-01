package controller

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/buberlo/droidve/internal/guestfiles"
	"github.com/gorilla/websocket"
)

func nativeID(id string) bool {
	switch id {
	case "ios", "ipados", "macos", "watchos", "tvos", "windows":
		return true
	}
	return false
}

// One authenticated browser at a time. Only an explicitly shared panel listens.
// The short-lived Android socket checks the controller UID in both directions.
func (h *vmHost) nativeScreen(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !nativeID(id) || os.Getenv("DROIDVE_MODULES") == "" || r.Header.Get("Origin") != "https://"+r.Host || !websocket.IsWebSocketUpgrade(r) {
		writeError(w, 403, "Guest screen unavailable")
		return
	}
	h.Lock()
	if h.console[id].done != nil {
		h.Unlock()
		writeError(w, 409, "Console in use")
		return
	}
	lease := consoleLease{consoleOwner(r), make(chan struct{})}
	h.console[id] = lease
	h.Unlock()
	defer func() { h.Lock(); close(lease.done); delete(h.console, id); delete(h.sharedFiles, id); h.Unlock() }()
	c, e := net.DialTimeout("unix", fmt.Sprintf("@dve-screen-%d-%s", os.Getuid(), id), time.Second)
	if e != nil {
		writeError(w, 409, "Select Share in the tablet guest console")
		return
	}
	defer c.Close()
	if !modulePeer(c.(*net.UnixConn)) {
		writeError(w, 403, "Invalid module")
		return
	}
	var flags [1]byte
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, e = io.ReadFull(c, flags[:]); e != nil {
		return
	}
	up := websocket.Upgrader{Subprotocols: []string{"binary"}}
	ws, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer ws.Close()
	defer watchConsole(r, ws)()
	h.Lock()
	if h.sharedFiles == nil {
		h.sharedFiles = map[string]bool{}
	}
	h.sharedFiles[id] = flags[0]&1 != 0
	h.Unlock()
	if ws.WriteMessage(websocket.BinaryMessage, flags[:]) != nil {
		return
	}
	ws.SetReadLimit(8192)
	go func() {
		defer ws.Close()
		defer c.Close()
		for {
			c.SetReadDeadline(time.Now().Add(8 * time.Second))
			var length uint32
			if binary.Read(c, binary.BigEndian, &length) != nil || length < 2 || length > 4<<20 {
				return
			}
			b := make([]byte, length)
			if _, err := io.ReadFull(c, b); err != nil {
				return
			}
			ws.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if ws.WriteMessage(websocket.BinaryMessage, b) != nil {
				return
			}
		}
	}()
	for {
		kind, b, err := ws.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || len(b) == 0 {
			return
		}
		// A power request is scoped to the current panel's explicit grant.
		if b[0] == 10 && (len(b) != 1 || flags[0]&4 == 0 || id == "windows") {
			continue
		}
		c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if binary.Write(c, binary.BigEndian, uint16(len(b))) != nil {
			return
		}
		if _, err = c.Write(b); err != nil {
			return
		}
	}
}

func (h *vmHost) nativeFiles(w http.ResponseWriter, r *http.Request) {
	dir := os.Getenv("DROIDVE_MODULES")
	id := r.PathValue("id")
	if !nativeID(id) || dir == "" || r.ContentLength < 0 || r.ContentLength > guestfiles.Limit {
		writeError(w, 400, "Invalid transfer")
		return
	}
	h.Lock()
	lease, ok := h.console[id]
	allowed := ok && lease.owner == consoleOwner(r) && h.sharedFiles[id]
	h.Unlock()
	if !allowed {
		writeError(w, 403, "Enable file transfer when sharing the guest")
		return
	}
	// Bind the entire upload to this grant. A reconnect with the same login
	// must not authorize bytes still arriving from an earlier console.
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, guestfiles.Limit))
	if err != nil || int64(len(data)) != r.ContentLength {
		writeError(w, 400, "Incomplete file")
		return
	}
	select {
	case <-lease.done:
		writeError(w, 403, "Console closed")
		return
	default:
	}
	var result bytes.Buffer
	err = guestfiles.ExchangeUntil(filepath.Dir(dir), []string{id, r.PathValue("op"), r.PathValue("name")}, bytes.NewReader(data), &result, lease.done)
	select {
	case <-lease.done:
		writeError(w, 403, "Console closed")
		return
	default:
	}
	if err != nil {
		writeError(w, 409, "Check the guest folder and filename. Existing files are preserved.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(result.Bytes())
}
