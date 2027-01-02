package controller

import (
	"net/http"

	"github.com/buberlo/droidve/internal/guestmod"
	"github.com/buberlo/droidve/internal/usermedia"
)

func (s *Server) mediaKinds() map[string]bool {
	out := map[string]bool{}
	store, err := usermedia.Open(s.cfg.DataDir)
	if err != nil {
		return out
	}
	list, err := store.List()
	if err != nil {
		return out
	}
	for _, rec := range list {
		out[rec.Kind] = true
	}
	return out
}

func (s *Server) handleListGuestModules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"modules": guestmod.List(s.cfg.DataDir, s.mediaKinds()),
		"note":    "AGPL modules run as separate processes. Each module keeps its own source offer.",
	})
}

func (s *Server) handleStartGuestModule(w http.ResponseWriter, r *http.Request) {
	info, err := guestmod.Start(s.cfg.DataDir, r.PathValue("id"), s.mediaKinds())
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}
