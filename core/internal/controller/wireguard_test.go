package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWireGuardLifetime(t *testing.T) {
	if d, ok := grantLifetime(nil); !ok || d != time.Hour {
		t.Fatal("default duration changed")
	}
	for _, minute := range []int{-1, 0, 1, 5, 15, 30, 60, 61, 1000000000} {
		d, ok := grantLifetime(&minute)
		if ok != (minute >= 1 && minute <= 60) || (ok && d != time.Duration(minute)*time.Minute) {
			t.Fatalf("invalid lifetime for %d", minute)
		}
	}
}

func TestWireGuardInvalidDuration(t *testing.T) {
	server := &Server{}
	for _, body := range []string{`{"durationMinutes":0}`, `{"durationMinutes":-1}`, `{"durationMinutes":61}`, `{"durationMinutes":1.5}`, `{"durationMinutes":"5"}`} {
		req := httptest.NewRequest(http.MethodPost, "https://test.local/api/v1/wireguard", strings.NewReader(body))
		req.Header.Set("Origin", "https://test.local")
		w := httptest.NewRecorder()
		server.wireguard(w, req)
		if w.Code != 400 || server.access.active != nil || (!strings.Contains(w.Body.String(), "duration") && !strings.Contains(w.Body.String(), "Invalid access request")) {
			t.Fatalf("unexpected result for %s: %d %s", body, w.Code, w.Body.String())
		}
	}
}
