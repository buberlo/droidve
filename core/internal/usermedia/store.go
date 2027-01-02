package usermedia

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Kinds are user-supplied images. DroidVE stores them and never redistributes them.
var Kinds = map[string]string{
	"windroid":  "Windows 10 Mobile image",
	"fnpocket":  "fnOS system package",
	"eka2l1":    "Symbian firmware",
	"minivmac":  "Classic Mac ROM or disk",
	"qemu":      "User-supplied QEMU disk or ISO",
	"droidmony": "HarmonyOS firmware",
}

type Record struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	SHA256   string    `json:"sha256"`
	Size     int64     `json:"size"`
	Imported time.Time `json:"imported"`
}

type Store struct {
	dir string
}

func Open(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, "user-media")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) List() ([]Record, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.dir, entry.Name(), "record.json"))
		if err != nil {
			continue
		}
		var rec Record
		if json.Unmarshal(raw, &rec) == nil {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (s *Store) Import(kind, name, expectSHA string, src io.Reader) (Record, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if _, ok := Kinds[kind]; !ok {
		return Record{}, fmt.Errorf("unknown media kind")
	}
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || strings.Contains(name, "..") {
		return Record{}, fmt.Errorf("invalid media name")
	}
	expectSHA = strings.ToLower(strings.TrimSpace(expectSHA))
	if len(expectSHA) != 64 {
		return Record{}, fmt.Errorf("SHA-256 is required")
	}
	if _, err := hex.DecodeString(expectSHA); err != nil {
		return Record{}, fmt.Errorf("SHA-256 is required")
	}
	tmp, err := os.CreateTemp(s.dir, "import-*")
	if err != nil {
		return Record{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(src, 32<<30))
	closeErr := tmp.Close()
	if err != nil {
		return Record{}, err
	}
	if closeErr != nil {
		return Record{}, closeErr
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != expectSHA {
		return Record{}, fmt.Errorf("SHA-256 mismatch")
	}
	id := kind + "-" + got[:16]
	destDir := filepath.Join(s.dir, id)
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return Record{}, err
	}
	dest := filepath.Join(destDir, name)
	if err := os.Rename(tmpName, dest); err != nil {
		return Record{}, err
	}
	rec := Record{ID: id, Kind: kind, Name: name, SHA256: got, Size: n, Imported: time.Now().UTC()}
	raw, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(filepath.Join(destDir, "record.json"), raw, 0o600); err != nil {
		return Record{}, err
	}
	return rec, nil
}

func (s *Store) Path(id string) (string, Record, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, id, "record.json"))
	if err != nil {
		return "", Record{}, fmt.Errorf("media not found")
	}
	var rec Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		return "", Record{}, err
	}
	return filepath.Join(s.dir, id, rec.Name), rec, nil
}

func (s *Store) Remove(id string) error {
	if strings.Contains(id, "/") || strings.Contains(id, "..") {
		return fmt.Errorf("invalid media id")
	}
	return os.RemoveAll(filepath.Join(s.dir, id))
}
