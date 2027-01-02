package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/buberlo/droidve/internal/containers"
)

func (s *Server) containerRPC(w http.ResponseWriter, r *http.Request, method string, params any, out any) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := s.hub.Call(ctx, node.ID, method, params, out); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if out == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleContainerBackends(w http.ResponseWriter, r *http.Request) {
	var out []containers.BackendInfo
	s.containerRPC(w, r, "containers_backends", map[string]any{}, &out)
}

func (s *Server) handleContainerImages(w http.ResponseWriter, r *http.Request) {
	var out []containers.Image
	s.containerRPC(w, r, "containers_images", map[string]string{"backend": r.URL.Query().Get("backend")}, &out)
}

func (s *Server) handleContainerPull(w http.ResponseWriter, r *http.Request) {
	var req containers.PullRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	var out containers.Image
	s.containerRPC(w, r, "containers_pull", req, &out)
}

func (s *Server) handleContainerList(w http.ResponseWriter, r *http.Request) {
	var out []containers.Container
	s.containerRPC(w, r, "containers_list", map[string]any{}, &out)
}

func (s *Server) handleContainerRun(w http.ResponseWriter, r *http.Request) {
	var req containers.RunRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	var out containers.Container
	s.containerRPC(w, r, "containers_run", req, &out)
}

func (s *Server) handleContainerStart(w http.ResponseWriter, r *http.Request) {
	var out containers.Container
	s.containerRPC(w, r, "containers_start", containers.IDRequest{ID: r.PathValue("id")}, &out)
}

func (s *Server) handleContainerStop(w http.ResponseWriter, r *http.Request) {
	var out containers.Container
	s.containerRPC(w, r, "containers_stop", containers.IDRequest{ID: r.PathValue("id")}, &out)
}

func (s *Server) handleContainerRemove(w http.ResponseWriter, r *http.Request) {
	s.containerRPC(w, r, "containers_remove", containers.IDRequest{ID: r.PathValue("id")}, nil)
}

func (s *Server) handleContainerLogs(w http.ResponseWriter, r *http.Request) {
	var out map[string]string
	s.containerRPC(w, r, "containers_logs", containers.LogsRequest{ID: r.PathValue("id"), Tail: 200}, &out)
}

func (s *Server) handleContainerVolumes(w http.ResponseWriter, r *http.Request) {
	var out []containers.Volume
	s.containerRPC(w, r, "containers_volumes", map[string]any{}, &out)
}

func (s *Server) handleContainerVolumeCreate(w http.ResponseWriter, r *http.Request) {
	var req containers.VolumeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	var out containers.Volume
	s.containerRPC(w, r, "containers_volume_create", req, &out)
}

func (s *Server) handleContainerCompose(w http.ResponseWriter, r *http.Request) {
	var req containers.ComposeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	var out []containers.Container
	s.containerRPC(w, r, "containers_compose", req, &out)
}
