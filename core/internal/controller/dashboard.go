package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type dashboardWidget struct {
	ID   string `json:"id"`
	Wide bool   `json:"wide"`
}
type dashboardLayout struct {
	Revision  uint64            `json:"revision"`
	Widgets   []dashboardWidget `json:"widgets"`
	Favorites []string          `json:"favorites"`
}

func (d dashboardLayout) valid() bool {
	if len(d.Favorites) > 128 || len(d.Widgets) > 8 || d.Widgets == nil {
		return false
	}
	seen := map[string]bool{}
	for _, w := range d.Widgets {
		switch w.ID {
		case "resources", "applications", "tasks", "alerts", "device", "backups":
		default:
			return false
		}
		if seen[w.ID] {
			return false
		}
		seen[w.ID] = true
	}
	for _, f := range d.Favorites {
		if strings.TrimSpace(f) == "" || len(f) > 180 || seen["fav:"+f] {
			return false
		}
		seen["fav:"+f] = true
	}
	return true
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.dashboardMu.Lock()
	defer s.dashboardMu.Unlock()
	path := filepath.Join(s.cfg.DataDir, "dashboard.json")
	layout := dashboardLayout{Widgets: []dashboardWidget{{"resources", true}, {"alerts", false}, {"device", false}, {"applications", true}}, Favorites: []string{}}
	data, err := os.ReadFile(path)
	if err == nil {
		if json.Unmarshal(data, &layout) != nil || !layout.valid() {
			writeError(w, 500, "Invalid dashboard layout")
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		writeError(w, 500, "Dashboard unavailable")
		return
	}
	// Older and partial clients may omit favorites. Always emit an array.
	if layout.Favorites == nil {
		layout.Favorites = []string{}
	}
	if r.Method == "PUT" {
		var next dashboardLayout
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
		if err != nil || json.Unmarshal(body, &next) != nil || !next.valid() {
			writeError(w, 400, "Invalid dashboard settings")
			return
		}
		if next.Revision != layout.Revision {
			writeError(w, 409, "Dashboard changed on another device. Reload before editing.")
			return
		}
		if next.Favorites == nil {
			next.Favorites = layout.Favorites
		}
		next.Revision++
		data, err = json.Marshal(next)
		if err == nil {
			err = os.WriteFile(path+".tmp", data, 0600)
		}
		if err == nil {
			err = os.Rename(path+".tmp", path)
		}
		if err != nil {
			writeError(w, 500, "Could not save dashboard")
			return
		}
		layout = next
	}
	writeJSON(w, 200, layout)
}
