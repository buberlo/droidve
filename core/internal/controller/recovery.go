package controller

import (
	"context"
	"encoding/json"
	"github.com/buberlo/droidve/internal/protocol"
	"net/http"
	"time"
)

func (s *Server) recovery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil || r.Header.Get("Origin") != "https://"+r.Host {
		writeError(w, 403, "Use the HTTPS dashboard")
		return
	}
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	var p protocol.RecoveryRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p) != nil {
		writeError(w, 400, "Invalid request")
		return
	}
	p.Instance = r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	var out json.RawMessage
	if e := s.hub.Call(ctx, node.ID, restoreMethod("recovery", p.PostgresID, p.RedisID, p.ModelID), p, &out); e != nil {
		writeRPCError(w, e)
		return
	}
	writeJSON(w, 200, out)
}

func restoreMethod(method, postgresID, redisID, modelID string) string {
	if modelID != "" {
		return method + "_model"
	}
	if postgresID != "" || redisID != "" {
		return method + "_dependencies"
	}
	return method
}
