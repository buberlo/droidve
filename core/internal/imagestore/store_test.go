package imagestore

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSignAndVerify(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "fixture.iso")
	if err = os.WriteFile(f, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	i, err := Sign(key, "ISO", "fixture.iso", f)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal([]Image{i})
	if _, err = Parse(data, pub); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Image){
		func(a *Image) { a.Name = "renamed.iso" }, func(a *Image) { a.Size++ }, func(a *Image) { a.Kind = "Service" },
		func(a *Image) { a.Digest = "0000000000000000000000000000000000000000000000000000000000000000" },
		func(a *Image) { a.Signature = nil },
	} {
		changed := i
		change(&changed)
		if changed.Valid(pub) {
			t.Fatal("altered record accepted")
		}
	}
	dup, _ := json.Marshal([]Image{i, i})
	if _, err = Parse(dup, pub); err == nil {
		t.Fatal("duplicate accepted")
	}
	if i.Valid(make([]byte, 32)) || i.Valid(nil) {
		t.Fatal("foreign key accepted")
	}
	if err = os.Symlink(f, f+".link"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Hash(f + ".link"); err == nil {
		t.Fatal("symlink accepted")
	}
}
