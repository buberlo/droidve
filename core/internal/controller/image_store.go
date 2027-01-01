package controller

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/hex"
	"fmt"
	"github.com/buberlo/droidve/internal/imagestore"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

//go:embed images.json
var signedImages []byte

//go:embed images.pub
var imageKey string

type imageResult struct {
	imagestore.Image
	Status string `json:"status"`
}

func trustedImages() ([]imagestore.Image, error) {
	key, err := hex.DecodeString(strings.TrimSpace(imageKey))
	if err != nil {
		return nil, err
	}
	return imagestore.Parse(signedImages, ed25519.PublicKey(key))
}
func (h *vmHost) imageDir(kind string) string {
	switch kind {
	case "ISO":
		return filepath.Join(h.root, "media")
	case "Service":
		return filepath.Join(filepath.Dir(h.root), "appliances")
	case "Firmware":
		return h.fw
	}
	return ""
}
func (h *vmHost) imageStatus(i imagestore.Image) string {
	dir := h.imageDir(i.Kind)
	if dir == "" {
		return "Not present"
	}
	size, digest, err := imagestore.Hash(filepath.Join(dir, i.Name))
	if os.IsNotExist(err) {
		return "Not present"
	}
	if err != nil {
		return "Unreadable"
	}
	if size != i.Size || digest != i.Digest {
		return "Mismatch"
	}
	return "Verified"
}
func (h *vmHost) verifyStore(w http.ResponseWriter, r *http.Request) {
	if !h.verifyMu.TryLock() {
		writeError(w, 409, "Another image verification is running")
		return
	}
	defer h.verifyMu.Unlock()
	images, err := trustedImages()
	if err != nil {
		writeError(w, 500, "Invalid image store signature")
		return
	}
	h.mediaMu.RLock()
	defer h.mediaMu.RUnlock()
	results := make([]imageResult, 0, len(images))
	known := map[string]bool{}
	for _, i := range images {
		if r.Context().Err() != nil {
			return
		}
		results = append(results, imageResult{i, h.imageStatus(i)})
		if i.Kind == "ISO" {
			known[i.Name] = true
		}
	}
	files, err := os.ReadDir(h.imageDir("ISO"))
	if err != nil {
		writeError(w, 500, "Cannot read ISO inventory")
		return
	}
	for _, f := range files {
		if !known[f.Name()] && isoName.MatchString(f.Name()) {
			results = append(results, imageResult{imagestore.Image{Kind: "ISO", Name: f.Name()}, "Unsigned"})
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"publicKey": strings.TrimSpace(imageKey), "images": results})
}
func (h *vmHost) checkSignedISO(name string) error {
	if name == "" {
		return nil
	}
	items, err := trustedImages()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Kind == "ISO" && item.Name == name && h.imageStatus(item) != "Verified" {
			return fmt.Errorf("ISO fails the signed image store check: %s", name)
		}
	}
	return nil // User-provided media remains available and is labeled Unsigned.
}
