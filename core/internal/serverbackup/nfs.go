package serverbackup

import (
	"archive/tar"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/nfsshare"
	"github.com/willscott/go-nfs-client/nfs"
)

type NFSFolder struct {
	nfsshare.Export
	Folder    string
	MountOnly bool
}

func nfsFolders(t *tar.Writer, inv *Inventory, rules []NFSFolder) error {
	if len(rules) > 32 {
		return fmt.Errorf("too many NFS rules")
	}
	seen := map[string]bool{}
	for _, q := range rules {
		ip, err := netip.ParseAddr(q.Host)
		if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLoopback() && q.Port >= 1024) || !path.IsAbs(q.Share) || path.Clean(q.Share) != q.Share || len(q.Share) > 256 || !fs.ValidPath(q.Folder) || len(q.Folder) > 240 || !q.MountOnly && (q.UID == 0 || q.GID == 0) {
			return fmt.Errorf("invalid NFS source")
		}
		for _, p := range []string{strings.TrimPrefix(q.Share, "/"), q.Folder} {
			if p == "" || p == "." {
				continue
			}
			for _, part := range strings.Split(p, "/") {
				if !validComponent(part) {
					return fmt.Errorf("invalid NFS path")
				}
			}
		}
		volume := fmt.Sprintf("nfs://%s:%d", q.Host, q.Port)
		key := volume + strings.TrimSuffix(path.Join(q.Share, q.Folder), "/") + "/"
		for prev := range seen {
			if strings.HasPrefix(key, prev) || strings.HasPrefix(prev, key) {
				return fmt.Errorf("overlapping NFS selections")
			}
		}
		seen[key] = true
		rule := FolderRule{Volume: volume + q.Share, Folder: q.Folder}
		if q.MountOnly {
			inv.MountOnly = append(inv.MountOnly, rule)
		} else {
			inv.Folders = append(inv.Folders, rule)
		}
	}
	for i, q := range rules {
		if q.MountOnly {
			continue
		}
		dest := fmt.Sprintf("files/recovered-nfs-%s-%02d", inv.Created.Format("20060102T150405.000000000"), i+1)
		if err := q.copyTo(t, inv, dest); err != nil {
			return fmt.Errorf("NFS folder %d: %w", i+1, err)
		}
	}
	return nil
}

func (q NFSFolder) copyTo(t *tar.Writer, inv *Inventory, dest string) error {
	v, err := q.Mount()
	if err != nil {
		return err
	}
	defer v.Close()
	timer := time.AfterFunc(20*time.Second, func() { v.Close() })
	defer timer.Stop()
	mkdir := func(p string) error {
		return t.WriteHeader(&tar.Header{Name: path.Join(dest, p), Mode: 0700, Typeflag: tar.TypeDir})
	}
	if q.Folder != "." {
		cur := "."
		for _, part := range strings.Split(q.Folder, "/") {
			if err = mkdir(cur); err != nil {
				return err
			}
			cur = path.Join(cur, part)
			st, _, e := v.Lookup(cur)
			if e != nil || !st.IsDir() {
				return fmt.Errorf("invalid NFS directory")
			}
		}
	}
	buf := make([]byte, 64<<10)
	var walk func(string, int) error
	walk = func(p string, depth int) error {
		if depth > 128 {
			return fmt.Errorf("NFS tree too deep")
		}
		if err := mkdir(p); err != nil {
			return err
		}
		timer.Reset(20 * time.Second)
		entries, err := v.ReadDirPlus(p)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, entry := range entries {
			part := entry.Name()
			if part == "." || part == ".." {
				continue
			}
			if !validComponent(part) || seen[part] {
				return fmt.Errorf("invalid NFS entry")
			}
			seen[part] = true
			name := path.Join(p, part)
			timer.Reset(20 * time.Second)
			st, handle, err := v.Lookup(name)
			if err != nil {
				return err
			}
			attr, ok := st.(*nfs.Fattr)
			if !ok || attr == nil {
				return fmt.Errorf("missing NFS attributes")
			}
			if attr.IsDir() {
				if err = walk(name, depth+1); err != nil {
					return err
				}
				continue
			}
			if attr.Type != nfs.NF3Reg || st.Size() < 0 {
				return fmt.Errorf("invalid NFS file")
			}
			f, err := v.Open(name)
			if err != nil {
				return err
			}
			if err = t.WriteHeader(&tar.Header{Name: path.Join(dest, name), Mode: 0600, Size: st.Size()}); err != nil {
				return err
			}
			r := io.NewSectionReader(f, 0, st.Size())
			for left := st.Size(); left > 0; {
				timer.Reset(20 * time.Second)
				n, e := io.ReadFull(r, buf[:min(int64(len(buf)), left)])
				if e != nil {
					return e
				}
				if _, e = t.Write(buf[:n]); e != nil {
					return e
				}
				left -= int64(n)
			}
			end, h, e := v.Lookup(name)
			if e != nil || string(h) != string(handle) || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
				return fmt.Errorf("NFS file changed during export")
			}
			inv.Files++
			inv.Bytes += st.Size()
		}
		return nil
	}
	return walk(q.Folder, 0)
}
