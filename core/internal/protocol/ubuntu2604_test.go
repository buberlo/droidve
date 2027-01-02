package protocol

import "testing"

func TestUbuntu2604Catalog(t *testing.T) {
	var found ApplianceManifest
	for _, m := range BuiltinAppliances() {
		if m.Metadata.Name == "ubuntu-2604" {
			found = m
		}
		if m.Metadata.Name == "ubuntu" && m.Metadata.Version != "24.04.5" {
			t.Fatalf("tested Ubuntu guest changed: %s", m.Metadata.Version)
		}
	}
	if found.Metadata.Name == "" {
		t.Fatal("ubuntu-2604 missing from the catalogue")
	}
	if found.Runtime.Adapter != "linux-pocketlinux" || found.Runtime.Arch != "arm64" || found.Image.SHA256 != "5a1906794ced63a71a8119c3f211ef5f0bbe0a243001b4bbd41fdf80c5b219fd" {
		t.Fatalf("unexpected Ubuntu 26.04 defaults: %+v", found)
	}
	if found.Image.URL != "https://cdimage.ubuntu.com/ubuntu-base/releases/26.04/release/ubuntu-base-26.04.1-base-arm64.tar.gz" {
		t.Fatalf("unexpected image URL %s", found.Image.URL)
	}
}
