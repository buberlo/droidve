package runtime

import (
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Cache only registry blobs in the worker's private, backup-excluded cache.
// Active transfers always own separate files in their instance directory.
const layerBudget int64 = 512 << 20

var layerLock sync.Mutex

func layerKey(digest string) string {
	raw, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(raw) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return ""
	}
	return raw + ".blob"
}

func cachedPrefix(dir string, l registryLayer) *os.File {
	layerLock.Lock()
	defer layerLock.Unlock()
	key := layerKey(l.Digest)
	if key == "" {
		return nil
	}
	path := filepath.Join(dir, key)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > l.Size || time.Since(st.ModTime()) > 24*time.Hour {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(st, info) {
		f.Close()
		return nil
	}
	// Opening before unlink keeps this reader independent of concurrent installs.
	if os.Remove(path) != nil {
		f.Close()
		return nil
	}
	return f
}

func saveLayer(dir string, l registryLayer, file string, budget int64) {
	key := layerKey(l.Digest)
	if key == "" {
		return
	}
	layerLock.Lock()
	defer layerLock.Unlock()
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > l.Size || st.Size() > budget {
		return
	}
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var retained []os.FileInfo
	used := st.Size()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".blob") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if name == key {
			if info.Size() >= st.Size() && time.Since(info.ModTime()) <= 24*time.Hour {
				return
			}
			continue
		}
		retained = append(retained, info)
		used += info.Size()
	}
	sort.Slice(retained, func(i, j int) bool { return retained[i].ModTime().Before(retained[j].ModTime()) })
	for _, old := range retained {
		if used <= budget && time.Since(old.ModTime()) <= 24*time.Hour {
			break
		}
		if os.Remove(filepath.Join(dir, old.Name())) == nil {
			used -= old.Size()
		}
	}
	if used <= budget {
		_ = os.Rename(file, filepath.Join(dir, key))
	}
}

func seedLayer(dir string, l registryLayer, dst *os.File) error {
	src := cachedPrefix(dir, l)
	if src == nil {
		return nil
	}
	defer src.Close()
	_, err := io.Copy(dst, io.LimitReader(src, l.Size))
	return err
}

// For images larger than the cache, do not evict their most expensive
// layers just before the next install gets to them. Keep unpack order intact.
func preferredLayers(layers []registryLayer, budget int64) map[string]bool {
	ranked := append([]registryLayer(nil), layers...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Size > ranked[j].Size })
	keep := make(map[string]bool)
	for _, l := range ranked {
		if l.Size <= 0 || l.Size > budget || keep[l.Digest] {
			continue
		}
		keep[l.Digest] = true
		budget -= l.Size
	}
	return keep
}
