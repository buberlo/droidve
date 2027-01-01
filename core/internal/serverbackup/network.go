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

	"github.com/buberlo/droidve/internal/smbshare"
)

// SMBFolder is input only. Never serialize login fields into the inventory.
type SMBFolder struct {
	smbshare.Login
	Folder    string
	MountOnly bool
}

func validComponent(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "/\\:\x00\r\n") && strings.TrimRight(name, " .") == name
}

func networkFolders(t *tar.Writer, inv *Inventory, folders []SMBFolder) error {
	if len(folders) > 32 {
		return fmt.Errorf("too many SMB rules")
	}
	for _, q := range folders {
		ip, err := netip.ParseAddr(q.Host)
		if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLoopback() && q.Port >= 1024) || !validComponent(q.Share) || len(q.Share) > 255 || len(q.Folder) > 240 || !fs.ValidPath(q.Folder) {
			return fmt.Errorf("invalid SMB source")
		}
		if q.Folder != "." {
			for _, part := range strings.Split(q.Folder, "/") {
				if !validComponent(part) {
					return fmt.Errorf("invalid SMB path")
				}
			}
		}
		if q.Port == 0 {
			q.Port = 445
		}
		rule := FolderRule{Volume: fmt.Sprintf("smb://%s:%d/%s", q.Host, q.Port, q.Share), Folder: q.Folder}
		for _, prev := range append(append([]FolderRule{}, inv.Folders...), inv.MountOnly...) {
			if strings.EqualFold(prev.Volume, rule.Volume) && (prev.Folder == "." || q.Folder == "." || strings.HasPrefix(strings.ToLower(q.Folder)+"/", strings.ToLower(prev.Folder)+"/") || strings.HasPrefix(strings.ToLower(prev.Folder)+"/", strings.ToLower(q.Folder)+"/")) {
				return fmt.Errorf("overlapping SMB selections")
			}
		}
		if q.MountOnly {
			inv.MountOnly = append(inv.MountOnly, rule)
			continue
		}
		if q.User == "" || q.Password == "" {
			return fmt.Errorf("missing SMB credentials")
		}
		inv.Folders = append(inv.Folders, rule)
	}
	for i, q := range folders {
		if q.MountOnly {
			continue
		}
		dest := fmt.Sprintf("files/recovered-smb-%s-%02d", inv.Created.Format("20060102T150405.000000000"), i+1)
		if err := q.copyTo(t, inv, dest); err != nil {
			return fmt.Errorf("SMB folder %d: %w", i+1, err)
		}
	}
	return nil
}

func (q SMBFolder) copyTo(t *tar.Writer, inv *Inventory, dest string) error {
	share, conn, release, err := q.Mount()
	if err != nil {
		return err
	}
	defer release()
	refresh := func() error { return conn.SetDeadline(time.Now().Add(20 * time.Second)) }
	mkdir := func(name string) error {
		return t.WriteHeader(&tar.Header{Name: name, Mode: 0700, Typeflag: tar.TypeDir})
	}
	if q.Folder != "." {
		if err := mkdir(dest); err != nil {
			return err
		}
		cur := "."
		for _, part := range strings.Split(q.Folder, "/") {
			cur = path.Join(cur, part)
			st, err := share.Lstat(cur)
			if err != nil || !st.IsDir() || st.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("invalid SMB directory")
			}
			if cur != q.Folder {
				if err = mkdir(path.Join(dest, cur)); err != nil {
					return err
				}
			}
		}
	}
	buf := make([]byte, 128<<10)
	return fs.WalkDir(share.DirFS("."), q.Folder, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = refresh(); err != nil {
			return err
		}
		if !fs.ValidPath(name) || name != "." && !validComponent(d.Name()) || d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("invalid SMB entry")
		}
		target := path.Join(dest, name)
		if d.IsDir() {
			return mkdir(target)
		}
		st, err := share.Lstat(name)
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("invalid SMB file")
		}
		f, err := share.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		if err = t.WriteHeader(&tar.Header{Name: target, Mode: 0600, Size: st.Size()}); err != nil {
			return err
		}
		for left := st.Size(); left > 0; {
			if err = refresh(); err != nil {
				return err
			}
			n, err := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
			if err != nil {
				return err
			}
			if _, err = t.Write(buf[:n]); err != nil {
				return err
			}
			left -= int64(n)
		}
		if err = refresh(); err != nil {
			return err
		}
		end, err := f.Stat()
		if err != nil || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
			return fmt.Errorf("SMB file changed during export")
		}
		inv.Files++
		inv.Bytes += st.Size()
		return nil
	})
}
