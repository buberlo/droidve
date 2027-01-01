package controller

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

const ntLimit = 65536

func ntTransfer(in io.Writer, out io.Reader, op string, text string) (string, int, error) {
	switch op {
	case "save":
		if len(text) > ntLimit {
			return "", 0, fmt.Errorf("note too large")
		}
		packet := make([]byte, 5+len(text))
		packet[0] = 'W'
		binary.LittleEndian.PutUint32(packet[1:], uint32(len(text)))
		copy(packet[5:], text)
		if _, err := in.Write(packet); err != nil {
			return "", 0, err
		}
	case "restore":
		if _, err := in.Write([]byte{'R'}); err != nil {
			return "", 0, err
		}
	default:
		return "", 0, fmt.Errorf("invalid action")
	}
	var n uint32
	if err := binary.Read(out, binary.LittleEndian, &n); err != nil {
		return "", 0, err
	}
	if n > ntLimit || (op == "save" && int(n) != len(text)) {
		return "", 0, fmt.Errorf("invalid response size")
	}
	if op == "save" {
		return "", int(n), nil
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(out, buf); err != nil {
		return "", 0, err
	}
	if !utf8.Valid(buf) {
		return "", 0, fmt.Errorf("invalid text")
	}
	return string(buf), int(n), nil
}

func (h *vmHost) ntScratch(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "https://"+r.Host {
		writeError(w, 403, "Invalid origin")
		return
	}
	if h.bin == "" {
		writeError(w, 503, "NT worker unavailable")
		return
	}
	if !h.ntMu.TryLock() {
		writeError(w, 409, "Another scratchpad is active")
		return
	}
	defer h.ntMu.Unlock()
	up := websocket.Upgrader{}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	defer watchConsole(r, ws)()
	ws.SetReadLimit(6*ntLimit + 1024)
	dir, err := os.MkdirTemp(h.root, ".nt-")
	if err != nil {
		return
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(h.bin, "libdvent_worker.so"), "--scratch")
	cmd.Dir = dir
	cmd.Env = []string{"TMPDIR=" + dir}
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	defer out.Close()
	if cmd.Start() != nil {
		return
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	timer := time.AfterFunc(5*time.Second, cancel)
	defer timer.Stop()
	var greeting [4]byte
	if _, err = io.ReadFull(out, greeting[:]); err != nil || string(greeting[:]) != "NT1\n" {
		return
	}
	timer.Stop()
	type message struct {
		Op    string `json:"op"`
		Text  string `json:"text"`
		Bytes int    `json:"bytes"`
		PID   int    `json:"pid"`
	}
	response := message{Op: "ready", PID: cmd.Process.Pid}
	saved := false
	for {
		ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if ws.WriteJSON(response) != nil {
			return
		}
		ws.SetReadDeadline(time.Now().Add(5 * time.Minute))
		var req message
		if ws.ReadJSON(&req) != nil {
			return
		}
		if req.Op == "stop" {
			return
		}
		if req.Op == "restore" && !saved {
			return
		}
		timer.Reset(5 * time.Second)
		text, n, err := ntTransfer(in, out, req.Op, req.Text)
		timer.Stop()
		if err != nil {
			return
		}
		saved = true
		response = message{Op: req.Op, Text: text, Bytes: n, PID: cmd.Process.Pid}
	}
}
