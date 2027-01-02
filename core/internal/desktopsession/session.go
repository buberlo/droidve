package desktopsession

import (
	"os"
	"path/filepath"
)

// TAWC is the chosen display path: a Wayland compositor plus an X11 bridge.
// Oronix is a full alternate runtime and is not linked here.
type Profile struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Available   bool   `json:"available"`
	Detail      string `json:"detail"`
	Compositor  string `json:"compositor"`
}

func socket() string {
	if env := os.Getenv("DROIDVE_WAYLAND_SOCKET"); env != "" {
		return env
	}
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		return filepath.Join(runtime, "wayland-0")
	}
	return ""
}

func compositorReady() (bool, string) {
	path := socket()
	if path == "" {
		return false, "No Wayland socket is configured. Start a TAWC-style compositor module before opening a desktop guest."
	}
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return false, "Wayland socket " + path + " is not present."
	}
	return true, "Wayland socket is present."
}

func Profiles() []Profile {
	ready, detail := compositorReady()
	items := []Profile{
		{ID: "phosh", Title: "Phosh", Compositor: "wayland"},
		{ID: "plasma-mobile", Title: "Plasma Mobile", Compositor: "wayland"},
		{ID: "flatpak", Title: "Flatpak desktop apps", Compositor: "wayland"},
		{ID: "x11", Title: "X11 desktop", Compositor: "x11"},
	}
	for i := range items {
		items[i].Available = ready
		items[i].Detail = detail
		if items[i].ID == "x11" {
			if _, err := os.Stat("/tmp/.X11-unix/X0"); err == nil {
				items[i].Available = true
				items[i].Detail = "X11 display :0 is present."
			} else if !ready {
				items[i].Detail = "No X11 display or Wayland socket is present."
			}
		}
	}
	return items
}
