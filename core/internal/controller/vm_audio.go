package controller

import (
	"io"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

// Drain even without a listener. A slow browser must never stall guest audio.
func drainPCM(pipe *os.File, frames chan []byte) {
	defer pipe.Close()
	defer close(frames)
	var header [44]byte
	if _, err := io.ReadFull(pipe, header[:]); err != nil || string(header[:4]) != "RIFF" {
		return
	}
	for {
		frame := make([]byte, 4096)
		if _, err := io.ReadFull(pipe, frame); err != nil {
			return
		}
		select {
		case frames <- frame:
		default:
		}
	}
}
func (h *vmHost) audio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.Lock()
	frames := h.audioFeeds[id]
	lease := h.console[id]
	if frames == nil || lease.done == nil || lease.owner != consoleOwner(r) || h.listening[id] {
		h.Unlock()
		writeError(w, 409, "Open a console first")
		return
	}
	h.listening[id] = true
	h.Unlock()
	defer func() { h.Lock(); delete(h.listening, id); h.Unlock() }()
	up := websocket.Upgrader{}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	defer watchConsole(r, ws)()
	done := make(chan struct{})
	go func() { defer close(done); ws.SetReadLimit(64); _, _, _ = ws.ReadMessage() }()
	for {
		select {
		case <-lease.done:
			return
		case <-done:
			return
		case data, ok := <-frames:
			if !ok {
				return
			}
			ws.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if ws.WriteMessage(websocket.BinaryMessage, data) != nil {
				return
			}
		}
	}
}
