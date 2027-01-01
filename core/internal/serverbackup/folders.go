package serverbackup

import (
	"archive/tar"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SourceChange identifies unavailable or replaced removable sources without exposing paths.
type SourceChange string

func (e SourceChange) Error() string { return string(e) }

// FolderRule is supplied only by the local operator. Restores never write to
// a mounted disk or trust old mount locations. A fresh export needs new consent.
type FolderRule struct {
	Volume string
	Folder string
}

func external(t *tar.Writer, inv *Inventory, rules, mountOnly []FolderRule, mounts map[string]string) error {
	if len(rules)+len(mountOnly) > 32 {
		return fmt.Errorf("too many folder rules")
	}
	// Validate exact spelling even on case-insensitive removable storage. A
	// misspelled exclusion must never silently turn into a full-drive backup.
	omitted := map[FolderRule]os.FileInfo{}
	selected := map[FolderRule]os.FileInfo{}
	for groupIndex, group := range [][]FolderRule{mountOnly, rules} {
		for _, r := range group {
			if !filepath.IsAbs(mounts[r.Volume]) || !filepath.IsLocal(r.Volume) || filepath.Base(r.Volume) != r.Volume || r.Volume == "." || !fs.ValidPath(r.Folder) {
				return SourceChange("invalid or disconnected drive")
			}
			if st, err := os.Lstat(mounts[r.Volume]); err != nil || !st.IsDir() {
				return SourceChange("drive unavailable")
			}
			root, err := os.OpenRoot(mounts[r.Volume])
			if err != nil {
				return err
			}
			info, err := exactFolder(root, r.Folder)
			root.Close()
			if err != nil {
				return err
			}
			for excluded := range omitted {
				if excluded.Volume == r.Volume && (excluded.Folder == "." || excluded.Folder == r.Folder || strings.HasPrefix(r.Folder, excluded.Folder+"/")) {
					return fmt.Errorf("conflicting folder rules")
				}
			}
			if groupIndex == 0 {
				omitted[r] = info
			} else {
				selected[r] = info
			}
		}
	}
	mountOnly = append(inv.MountOnly, mountOnly...)
	inv.MountOnly = mountOnly
	if len(mountOnly) > 0 {
		data, err := json.Marshal(mountOnly)
		if err != nil {
			return err
		}
		name := "files/recovered-mounts-" + inv.Created.Format("20060102T150405.000000000") + ".json"
		if err = t.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(data))}); err != nil {
			return err
		}
		if _, err = t.Write(data); err != nil {
			return err
		}
		inv.Files++
		inv.Bytes += int64(len(data))
	}
	if len(rules) == 0 {
		return nil
	}
	seen := map[string]bool{}
	base := "files/recovered-drives-" + inv.Created.Format("20060102T150405.000000000")
	mkdir := func(path string) error {
		if seen[path] {
			return nil
		}
		seen[path] = true
		return t.WriteHeader(&tar.Header{Name: path, Mode: 0700, Typeflag: tar.TypeDir})
	}
	if err := mkdir(base); err != nil {
		return err
	}
	for _, r := range rules {
		folder := r.Folder
		src := mounts[r.Volume]
		if !filepath.IsAbs(src) || !filepath.IsLocal(r.Volume) || filepath.Base(r.Volume) != r.Volume || r.Volume == "." || !filepath.IsLocal(folder) || filepath.Clean(folder) != folder {
			return SourceChange("invalid or disconnected drive")
		}
		info, e := os.Lstat(src)
		if e != nil || !info.IsDir() {
			return SourceChange("drive unavailable")
		}
		root, e := os.OpenRoot(src)
		if e != nil {
			return e
		}
		e = func() error {
			defer root.Close()
			dest := base + "/" + r.Volume
			if err := mkdir(dest); err != nil {
				return err
			}
			cur := "."
			for _, part := range strings.Split(folder, "/") {
				cur = filepath.Join(cur, part)
				st, err := root.Lstat(cur)
				if err != nil || !st.IsDir() {
					return SourceChange("missing folder or symbolic link")
				}
				if err = mkdir(filepath.Join(dest, cur)); err != nil {
					return err
				}
			}
			err := fs.WalkDir(root.FS(), folder, func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if expected, skip := omitted[FolderRule{r.Volume, name}]; skip {
					info, err := d.Info()
					if err != nil || !d.IsDir() || !os.SameFile(info, expected) {
						return SourceChange("excluded directory changed")
					}
					return fs.SkipDir
				}
				target := filepath.Join(dest, name)
				if d.IsDir() {
					return mkdir(target)
				}
				if seen[target] {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					return fmt.Errorf("linked external files are unsupported")
				}
				st, err := d.Info()
				if err != nil || !st.Mode().IsRegular() {
					return fmt.Errorf("invalid external file")
				}
				f, err := root.Open(name)
				if err != nil {
					return err
				}
				defer f.Close()
				if err = t.WriteHeader(&tar.Header{Name: target, Mode: 0600, Size: st.Size()}); err != nil {
					return err
				}
				n, err := io.Copy(t, f)
				// An open descriptor can survive replacement of its path.
				end, check := f.Stat()
				current, lookup := root.Lstat(name)
				if lookup != nil || !os.SameFile(st, current) || check != nil || !os.SameFile(st, end) {
					return SourceChange("external file replaced during export")
				}
				if err != nil {
					return err
				}
				if n != st.Size() || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
					return SourceChange("external data changed during export")
				}
				inv.Bytes += n
				inv.Files++
				seen[target] = true
				return nil
			})
			if err != nil {
				return err
			}
			final, err := os.Lstat(src)
			if err != nil || !os.SameFile(info, final) {
				return SourceChange("drive changed during export")
			}
			return nil
		}()
		if e != nil {
			return e
		}
	}
	for r, expected := range selected {
		st, err := os.Lstat(filepath.Join(mounts[r.Volume], r.Folder))
		if err != nil || !os.SameFile(expected, st) {
			return SourceChange("selected directory changed")
		}
	}
	for r, expected := range omitted {
		st, err := os.Lstat(filepath.Join(mounts[r.Volume], r.Folder))
		if err != nil || !os.SameFile(expected, st) {
			return SourceChange("excluded directory changed")
		}
	}
	inv.Folders = append(inv.Folders, rules...)
	return nil
}

func exactFolder(root *os.Root, path string) (os.FileInfo, error) {
	cur := "."
	if path != "." {
		for _, part := range strings.Split(path, "/") {
			entries, err := fs.ReadDir(root.FS(), cur)
			if err != nil {
				return nil, err
			}
			found := false
			for _, entry := range entries {
				if entry.Name() == part && entry.IsDir() {
					found = true
					break
				}
			}
			if !found {
				return nil, SourceChange("missing folder or symbolic link")
			}
			cur = filepath.Join(cur, part)
		}
	}
	return root.Lstat(cur)
}
