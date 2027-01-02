package controller

import (
	"net/http"

	"github.com/buberlo/droidve/internal/desktopsession"
)

func (s *Server) handleDesktopSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"profiles": desktopsession.Profiles(),
		"choice":   "TAWC-style Wayland compositor with an X11 bridge",
		"note":     "Phone shells and Flatpak guests stay experimental until the compositor answers on the Astra.",
	})
}
