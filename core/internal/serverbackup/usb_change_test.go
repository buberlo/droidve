package serverbackup

import (
	"crypto/rand"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/buberlo/droidve/internal/vault"
)

type changeDuringExport struct {
	io.Writer
	written int
	change  func()
}

func (w *changeDuringExport) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.written += n
	if w.change != nil && w.written >= 128<<10 {
		w.change()
		w.change = nil
	}
	return n, err
}

func TestUSBInterruptedExport(t *testing.T) {
	for _, kind := range []string{"drive", "folder", "file"} {
		t.Run(kind, func(t *testing.T) {
			base := t.TempDir()
			home := filepath.Join(base, "home")
			drive := filepath.Join(base, "USB")
			folder := filepath.Join(drive, "Photos")
			file := filepath.Join(folder, "sample")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(os.MkdirAll(filepath.Join(home, "files/controller"), 0700))
			must(os.WriteFile(filepath.Join(home, "files/controller/state.json"), []byte("{}"), 0600))
			must(os.MkdirAll(folder, 0700))
			data := make([]byte, 2<<20)
			_, err := rand.Read(data)
			must(err)
			must(os.WriteFile(file, data, 0600))
			pub, secret, err := vault.Kit()
			must(err)
			cfg := Settings{Password: "disposable test password", Recipient: pub, Mounts: map[string]string{"USB": drive}, Folders: []FolderRule{{"USB", "Photos"}}}
			path := map[string]string{"drive": drive, "folder": folder, "file": file}[kind]
			partial := filepath.Join(base, "partial")
			f, err := os.Create(partial)
			must(err)
			w := &changeDuringExport{Writer: f, change: func() {
				must(os.Rename(path, filepath.Join(base, "offline")))
				if kind == "folder" {
					// Keep the file identity unchanged to isolate directory replacement.
					must(os.MkdirAll(folder, 0700))
					must(os.Rename(filepath.Join(base, "offline", "sample"), file))
				} else if kind == "file" {
					must(os.MkdirAll(folder, 0700))
					must(os.WriteFile(file, make([]byte, len(data)), 0600))
				}
			}}
			err = ExportTo(home, w, "fixture", cfg)
			must(f.Close())
			if w.change != nil || err == nil {
				t.Fatal("USB simulation accepted changed source", kind, err)
			}
			want := map[string]string{"drive": "drive changed during export", "folder": "selected directory changed", "file": "external file replaced during export"}
			if err.Error() != want[kind] {
				t.Fatalf("unexpected failure for %s: %v", kind, err)
			}
			if _, err = Restore(partial, filepath.Join(base, "bad"), Settings{Password: secret, Kit: true}, 8<<20); err == nil {
				t.Fatal("partial accepted")
			}
			if kind == "drive" {
				failed := filepath.Join(base, "missing.dve")
				if Export(home, failed, "fixture", cfg) == nil {
					t.Fatal("missing drive accepted")
				}
				for _, p := range []string{drive, failed} {
					if _, err = os.Lstat(p); !os.IsNotExist(err) {
						t.Fatal("unexpected fallback or partial output", err)
					}
				}
			} else {
				if kind == "folder" {
					must(os.Rename(file, filepath.Join(base, "offline", "sample")))
				}
				must(os.Rename(path, filepath.Join(base, "replacement")))
			}
			must(os.Rename(filepath.Join(base, "offline"), path))
			archive := filepath.Join(base, "complete")
			must(Export(home, archive, "fixture", cfg))
			must(os.Rename(drive, filepath.Join(base, "detached")))
			dst := filepath.Join(base, "restore")
			_, err = Restore(archive, dst, Settings{Password: secret, Kit: true}, 8<<20)
			must(err)
			paths, err := filepath.Glob(filepath.Join(dst, "files/recovered-drives-*/USB/Photos/sample"))
			must(err)
			if len(paths) != 1 {
				t.Fatal("missing recovered file")
			}
			got, err := os.ReadFile(paths[0])
			must(err)
			if sha256.Sum256(got) != sha256.Sum256(data) {
				t.Fatal("restored bytes changed")
			}
			t.Log("USB simulation", kind, "change and partial archive rejected, retry and offline SHA-256 verified")
		})
	}
}
