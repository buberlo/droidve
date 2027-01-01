// Package imagestore verifies detached DroidVE distribution signatures.
// It never writes to the original images or supplies Android firmware keys.
package imagestore

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Image struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Digest    string `json:"sha256"`
	Signature []byte `json:"signature"`
}

func (i Image) message() []byte {
	return []byte(fmt.Sprintf("DroidVE Image Store v1\n%s\n%s\n%d\n%s\n", i.Kind, i.Name, i.Size, i.Digest))
}
func (i Image) Valid(pub ed25519.PublicKey) bool {
	_, err := hex.DecodeString(i.Digest)
	return err == nil && len(i.Digest) == 64 && i.Size > 0 && filepath.IsLocal(i.Name) &&
		filepath.Base(i.Name) == i.Name && !strings.ContainsAny(i.Name, "\r\n\\") &&
		(i.Kind == "ISO" || i.Kind == "Service" || i.Kind == "Firmware") &&
		len(pub) == ed25519.PublicKeySize && ed25519.Verify(pub, i.message(), i.Signature)
}
func Hash(path string) (int64, string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, "", err
	}
	if !info.Mode().IsRegular() {
		return 0, "", fmt.Errorf("not a regular image")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(info, after) || n != info.Size() || n != after.Size() || !after.ModTime().Equal(info.ModTime()) {
		return 0, "", fmt.Errorf("image changed while reading")
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}
func Sign(key ed25519.PrivateKey, kind, name, path string) (Image, error) {
	n, d, err := Hash(path)
	if err != nil {
		return Image{}, err
	}
	i := Image{kind, name, n, d, nil}
	i.Signature = ed25519.Sign(key, i.message())
	if !i.Valid(key.Public().(ed25519.PublicKey)) {
		return Image{}, fmt.Errorf("invalid image: %s", name)
	}
	return i, nil
}
func Parse(data []byte, pub ed25519.PublicKey) ([]Image, error) {
	var images []Image
	if err := json.Unmarshal(data, &images); err != nil || len(images) == 0 {
		return nil, fmt.Errorf("empty or malformed image store")
	}
	seen := map[string]bool{}
	for _, i := range images {
		k := i.Kind + "/" + i.Name
		if seen[k] || !i.Valid(pub) {
			return nil, fmt.Errorf("duplicate or invalid signature: %s", k)
		}
		seen[k] = true
	}
	return images, nil
}
