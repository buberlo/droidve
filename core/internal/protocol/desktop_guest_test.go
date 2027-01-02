package protocol

import "testing"

func TestDesktopGuestCatalog(t *testing.T) {
	want := map[string]bool{"debian-phosh": false, "debian-plasma-mobile": false, "debian-flatpak": false}
	for _, m := range BuiltinAppliances() {
		if _, ok := want[m.Metadata.Name]; ok {
			want[m.Metadata.Name] = true
			if m.Runtime.Adapter != "linux-pocketlinux" || m.Requirements.Headless {
				t.Fatalf("unexpected desktop guest: %+v", m)
			}
		}
	}
	for id, ok := range want {
		if !ok {
			t.Fatalf("missing %s", id)
		}
	}
}
