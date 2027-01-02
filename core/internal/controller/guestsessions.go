package controller

import (
	"net/http"

	"github.com/buberlo/droidve/internal/guestsessions"
	"github.com/buberlo/droidve/internal/usermedia"
)

func guestsessionsList(s *Server) []guestsessions.Session {
	media := map[string]bool{}
	if store, err := usermedia.Open(s.cfg.DataDir); err == nil {
		if list, err := store.List(); err == nil {
			for _, rec := range list {
				media[rec.Kind] = true
			}
		}
	}
	return guestsessions.List(media)
}

func (s *Server) handleGuestSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions": guestsessionsList(s),
		"note":     "These sessions use user-supplied media where required. Runtimes that are not packaged stay unavailable.",
	})
}
