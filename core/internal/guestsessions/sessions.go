package guestsessions

import "os"

type Session struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	MediaKind string `json:"mediaKind,omitempty"`
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
}

var catalog = []Session{
	{ID: "windroid", Title: "Windows 10 Mobile", MediaKind: "windroid", Detail: "Import a user-supplied Windows 10 Mobile image. The WinDroid runtime is not packaged."},
	{ID: "fnpocket", Title: "fnOS", MediaKind: "fnpocket", Detail: "Import a user-supplied fnOS package. The PRoot fnOS runtime is not packaged."},
	{ID: "eka2l1", Title: "Symbian", MediaKind: "eka2l1", Detail: "Import user-supplied Symbian firmware. The EKA2L1 emulator is not packaged."},
	{ID: "minivmac", Title: "Classic Mac OS", MediaKind: "minivmac", Detail: "Import a user-supplied ROM. The Mini vMac emulator is not packaged."},
	{ID: "vectras", Title: "User QEMU image", MediaKind: "qemu", Detail: "Import a user-supplied disk. Boot stays blocked when KVM is missing. Software CPU emulation is not used."},
	{ID: "winlator", Title: "Winlator", Detail: "Wine plus Box64 is not packaged. DroidX already offers Wine ARM64. x86 Windows apps need a device run after a Box64 module exists."},
	{ID: "droiddeck", Title: "DroidDeck", Detail: "The Steam, FEX and Proton stack is not packaged. It needs a GPU device run before it can be offered."},
}

func List(media map[string]bool) []Session {
	kvm := false
	if _, err := os.Stat("/dev/kvm"); err == nil {
		kvm = true
	}
	out := make([]Session, len(catalog))
	for i, item := range catalog {
		out[i] = item
		if item.MediaKind != "" && !media[item.MediaKind] {
			out[i].Detail = "Import user-supplied " + item.MediaKind + " media first. " + item.Detail
			continue
		}
		if item.ID == "vectras" && !kvm {
			out[i].Detail = "User media is present, but this host has no KVM. The ISO workflow does not fall back to software emulation."
			continue
		}
		out[i].Available = false
		out[i].Detail = item.Detail + " Media or host checks passed where required. The runtime still needs an Astra test before it can start."
	}
	return out
}
