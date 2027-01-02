package guestsessions

import "testing"

func TestSessionsRequireMedia(t *testing.T) {
	list := List(nil)
	if len(list) != 7 {
		t.Fatalf("got %d sessions", len(list))
	}
	for _, s := range list {
		if s.Available {
			t.Fatalf("%s should not be available yet", s.ID)
		}
	}
	ready := List(map[string]bool{"minivmac": true, "qemu": true, "windroid": true, "fnpocket": true, "eka2l1": true})
	for _, s := range ready {
		if s.ID == "minivmac" && s.Available {
			t.Fatal("runtime is still unpackaged")
		}
	}
}
