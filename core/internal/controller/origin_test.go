package controller

import (
	"net/http/httptest"
	"testing"
)

func TestControllerOrigin(t *testing.T) {
	r := httptest.NewRequest("POST", "https://astra:8443/api/v1/dashboard", nil)
	for origin, ok := range map[string]bool{"": true, "https://astra:8443": true, "http://astra:8443": false, "null": false, "https://astra:20000": false} {
		r.Header.Set("Origin", origin)
		if controllerOrigin(r) != ok {
			t.Errorf("origin %q", origin)
		}
	}
	if guestCookie(" droidve_session=guest; Secure") || !guestCookie("service=abc") {
		t.Fatal("incorrect cookie isolation")
	}
}
