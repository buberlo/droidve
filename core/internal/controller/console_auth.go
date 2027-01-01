package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

type consoleAuthKey struct{}

// Keep the original credentials and identity for the lifetime of an upgraded
// console. The request routed by ServeMux may later change path or headers.
func (s *Server) withConsoleAuth(r *http.Request, user, credential string) *http.Request {
	original := r.Clone(r.Context())
	valid := func() bool {
		current, key, ok := s.requestCredential(original)
		return ok && current == user && key == credential
	}
	return r.WithContext(context.WithValue(r.Context(), consoleAuthKey{}, valid))
}

// Close also wakes an idle reader so the handler releases the module and its
// file grant. The storage bridge has a separate connection lifecycle.
func watchConsole(r *http.Request, ws *websocket.Conn) func() {
	valid, ok := r.Context().Value(consoleAuthKey{}).(func() bool)
	if !ok || !valid() {
		ws.Close()
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-r.Context().Done():
				ws.Close()
				return
			case <-ticker.C:
				if !valid() {
					ws.Close()
					return
				}
			}
		}
	}()
	return func() { close(done) }
}
