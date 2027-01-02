package desktopsession

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfilesNeedCompositor(t *testing.T) {
	t.Setenv("DROIDVE_WAYLAND_SOCKET", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("XDG_RUNTIME_DIR", "")
	for _, p := range Profiles() {
		if p.ID != "x11" && p.Available {
			t.Fatalf("%s should wait for a compositor", p.ID)
		}
	}
	path := filepath.Join(t.TempDir(), "wayland-0")
	if err := os.WriteFile(path, []byte("sock"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DROIDVE_WAYLAND_SOCKET", path)
	for _, p := range Profiles() {
		if p.ID == "phosh" && !p.Available {
			t.Fatal("phosh should become available when the socket exists")
		}
	}
}
