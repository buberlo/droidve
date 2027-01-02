package controller

import (
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/buberlo/droidve/internal/usermedia"
)

func (s *Server) mediaStore() (*usermedia.Store, error) {
	return usermedia.Open(s.cfg.DataDir)
}

func (s *Server) handleListUserMedia(w http.ResponseWriter, r *http.Request) {
	store, err := s.mediaStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	list, err := store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"media": list,
		"kinds": usermedia.Kinds,
		"note":  "User-supplied images stay on this controller. DroidVE does not redistribute them.",
	})
}

func (s *Server) handleImportUserMedia(w http.ResponseWriter, r *http.Request) {
	store, err := s.mediaStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart upload required")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()
	rec, err := store.Import(r.FormValue("kind"), hdr.Filename, r.FormValue("sha256"), file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleDeleteUserMedia(w http.ResponseWriter, r *http.Request) {
	store, err := s.mediaStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := store.Remove(r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUserMediaFile(w http.ResponseWriter, r *http.Request) {
	store, err := s.mediaStore()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	path, rec, err := store.Path(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "media file missing")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-DroidVE-SHA256", rec.SHA256)
	w.Header().Set("Content-Disposition", "attachment; filename="+strings.ReplaceAll(rec.Name, "\"", ""))
	_, _ = io.Copy(w, f)
}
