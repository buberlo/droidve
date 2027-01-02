package usermedia

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestImportChecksDigestAndStoresLocally(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	body := "user-supplied-image"
	sum := sha256.Sum256([]byte(body))
	digest := hex.EncodeToString(sum[:])
	rec, err := store.Import("minivmac", "MacROM.bin", digest, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if rec.SHA256 != digest || rec.Kind != "minivmac" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	if _, err := store.Import("minivmac", "MacROM.bin", strings.Repeat("0", 64), strings.NewReader(body)); err == nil {
		t.Fatal("digest mismatch should fail")
	}
	if _, err := store.Import("sailfish", "image.bin", digest, strings.NewReader(body)); err == nil {
		t.Fatal("unsupported kind should fail")
	}
	list, err := store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %+v", err, list)
	}
}
