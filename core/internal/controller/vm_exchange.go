package controller

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

const maxTransfer = 256 << 20

var exchangeName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,149}$")

type transfer struct {
	Action, Name string
	Size         int64
}

// The guest agent exposes a single exchange directory. Never accept guest
// names as host paths, and never render transferred data in the UI origin.
func (h *vmHost) exchange(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.Lock()
	lease := h.console[id]
	ok := h.procs[id] != nil && lease.done != nil && lease.owner == consoleOwner(r)
	h.Unlock()
	if !ok {
		writeError(w, 409, "Connect a console first")
		return
	}
	q := transfer{r.PathValue("op"), r.PathValue("name"), r.ContentLength}
	switch q.Action {
	case "send", "receive":
		if !exchangeName.MatchString(q.Name) {
			writeError(w, 400, "Invalid file name")
			return
		}
	case "copy", "paste":
		q.Name = "clipboard"
	default:
		writeError(w, 400, "Unknown transfer")
		return
	}
	if q.Size < 0 || q.Size > maxTransfer || q.Action == "paste" && q.Size > 1<<20 {
		writeError(w, 413, "Invalid transfer size")
		return
	}
	c, err := net.DialTimeout("unix", filepath.Join(h.root, id, "exchange"), time.Second)
	if err != nil {
		writeError(w, 503, "Exchange port unavailable")
		return
	}
	defer c.Close()
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-lease.done:
			c.Close()
		case <-finished:
		}
	}()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if err = json.NewEncoder(c).Encode(q); err != nil {
		writeError(w, 502, "Guest connection failed")
		return
	}
	input := bufio.NewReader(c)
	response := func() (int64, error) {
		line, prefix, err := input.ReadLine()
		if prefix || err != nil {
			return 0, fmt.Errorf("guest agent unavailable")
		}
		return strconv.ParseInt(string(line), 10, 64)
	}
	n, err := response()
	if err != nil || n < 0 || n > maxTransfer || q.Action == "copy" && n > 1<<20 {
		writeError(w, 409, "Start the guest helper and check file name or clipboard")
		return
	}
	c.SetDeadline(time.Now().Add(3 * time.Minute))
	if q.Action == "send" || q.Action == "paste" {
		if _, err = io.CopyN(c, r.Body, q.Size); err != nil {
			writeError(w, 502, "Transfer interrupted")
			return
		}
		if n, err = response(); err != nil || n != q.Size {
			writeError(w, 502, "Guest did not confirm transfer")
			return
		}
		writeJSON(w, 200, true)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
	w.Header().Set("Content-Disposition", "attachment")
	if _, err = io.CopyN(w, input, n); err != nil {
		panic(http.ErrAbortHandler)
	}
}
