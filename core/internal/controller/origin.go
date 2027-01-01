package controller

import (
	"net/http"
	"strings"
)

// Browser cookies are shared between the service and dashboard ports.
// Requests with a browser Origin must come from the dashboard itself.
func controllerOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	scheme := "https://"
	if r.TLS == nil {
		scheme = "http://"
	}
	return strings.EqualFold(origin, scheme+r.Host)
}

func guestCookie(line string) bool {
	name, _, ok := strings.Cut(line, "=")
	return ok && !strings.EqualFold(strings.TrimSpace(name), sessionCookieName)
}
