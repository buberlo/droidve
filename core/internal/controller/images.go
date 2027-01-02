package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/buberlo/droidve/internal/protocol"
)

type cachedImageHash struct {
	size    int64
	modNano int64
	sha256  string
}

type imageHashCache struct {
	mu      sync.RWMutex
	entries map[string]cachedImageHash
}

func newImageHashCache() *imageHashCache {
	return &imageHashCache{
		entries: make(map[string]cachedImageHash),
	}
}

func (c *imageHashCache) sha256File(path string, info os.FileInfo) (string, error) {
	c.mu.RLock()
	if ent, ok := c.entries[path]; ok && ent.size == info.Size() && ent.modNano == info.ModTime().UnixNano() {
		c.mu.RUnlock()
		return ent.sha256, nil
	}
	c.mu.RUnlock()

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))

	c.mu.Lock()
	c.entries[path] = cachedImageHash{
		size:    info.Size(),
		modNano: info.ModTime().UnixNano(),
		sha256:  sum,
	}
	c.mu.Unlock()
	return sum, nil
}

func isAllowedImageExtension(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".tgz") ||
		strings.HasSuffix(lower, ".tar.zst")
}

// sanitizeImageFilename strictly rejects path traversal, slashes, hidden names, and unsupported extensions.
func sanitizeImageFilename(raw string) (string, bool) {
	if raw == "" || strings.ContainsAny(raw, `/\`) || strings.ContainsRune(raw, 0) {
		return "", false
	}
	if strings.Contains(raw, "..") || strings.HasPrefix(raw, ".") {
		return "", false
	}
	base := filepath.Base(raw)
	if base != raw || base == "." || base == ".." {
		return "", false
	}
	if !isAllowedImageExtension(base) {
		return "", false
	}
	return base, true
}

func (s *Server) locateImage(filename string) (string, os.FileInfo, bool) {
	for _, dir := range s.applianceDirs() {
		absDir, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		candidate := filepath.Join(absDir, filename)
		absCandidate, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if !strings.HasPrefix(absCandidate, absDir+string(os.PathSeparator)) {
			continue
		}
		info, err := os.Stat(absCandidate)
		if err != nil || info.IsDir() {
			continue
		}
		return absCandidate, info, true
	}
	return "", nil, false
}

func (s *Server) authenticateAgentHeaders(r *http.Request) (*protocol.NodeRecord, bool) {
	nodeID := strings.TrimSpace(r.Header.Get("X-DroidVE-Node-ID"))
	nodeToken := strings.TrimSpace(r.Header.Get("X-DroidVE-Node-Token"))
	if nodeID == "" || nodeToken == "" {
		return nil, false
	}
	node, ok := s.store.AuthenticateNode(nodeID, nodeToken)
	if !ok || !node.Approved {
		return nil, false
	}
	return node, true
}

func (s *Server) requireAuthOrAgent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.authenticateRequest(r); ok {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := s.authenticateAgentHeaders(r); ok {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "authentication required")
	})
}

func (s *Server) handleListImages(w http.ResponseWriter, r *http.Request) {
	seen := make(map[string]bool)
	images := make([]protocol.ImageInfo, 0)

	for _, dir := range s.applianceDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name, ok := sanitizeImageFilename(e.Name())
			if !ok || seen[name] {
				continue
			}
			fullPath := filepath.Join(dir, name)
			info, err := os.Stat(fullPath)
			if err != nil || info.IsDir() {
				continue
			}
			sum, err := s.imageHashes.sha256File(fullPath, info)
			if err != nil {
				continue
			}
			seen[name] = true
			images = append(images, protocol.ImageInfo{
				Filename:  name,
				SizeBytes: info.Size(),
				SHA256:    sum,
				ModTime:   info.ModTime().UTC(),
				URL:       "/api/v1/images/" + name,
			})
		}
	}

	sort.Slice(images, func(i, j int) bool {
		return images[i].Filename < images[j].Filename
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"appliance_dir": s.applianceDir,
		"images":        images,
	})
}

func (s *Server) handleDownloadImage(w http.ResponseWriter, r *http.Request) {
	rawName := r.PathValue("filename")
	filename, ok := sanitizeImageFilename(rawName)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid image filename")
		return
	}

	fullPath, info, found := s.locateImage(filename)
	if !found {
		if r.Method == http.MethodHead {
			writeError(w, http.StatusNotFound, fmt.Sprintf("image %q not found in appliance directory %q", filename, s.applianceDir))
			return
		}
		if err := s.ensureControllerImage(r.Context(), filename); err != nil {
			status := http.StatusNotFound
			if strings.Contains(err.Error(), "offline") || strings.Contains(err.Error(), "unreachable") {
				status = http.StatusServiceUnavailable
			} else if strings.Contains(err.Error(), "SHA-256") || strings.Contains(err.Error(), "signature") {
				status = http.StatusBadGateway
			} else if !strings.Contains(err.Error(), "not found in appliance directory") {
				status = http.StatusBadGateway
			}
			writeError(w, status, err.Error())
			return
		}
		fullPath, info, found = s.locateImage(filename)
		if !found {
			writeError(w, http.StatusNotFound, fmt.Sprintf("image %q not found in appliance directory %q", filename, s.applianceDir))
			return
		}
	} else if err := s.verifyLocalImage(fullPath, info, filename); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	sum, err := s.imageHashes.sha256File(fullPath, info)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash image file")
		return
	}

	f, err := os.Open(fullPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to open image file")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-DroidVE-SHA256", sum)

	http.ServeContent(w, r, filename, info.ModTime(), f)
}
