package guestfiles

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
)

const Limit = 16 << 20

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)
var errInvalid = errors.New("invalid or unavailable guest exchange")

// Descend one real directory at a time, retaining a confined directory handle.
func openDir(base *os.Root, path string) (*os.Root, error) {
	d, err := base.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(path, "/") {
		st, e := d.Lstat(part)
		if e != nil || !st.IsDir() {
			d.Close()
			return nil, errInvalid
		}
		next, e := d.OpenRoot(part)
		d.Close()
		if e != nil {
			return nil, e
		}
		d = next
	}
	return d, nil
}

func readRegular(d *os.Root, name string, limit int64) ([]byte, error) {
	f, e := d.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > limit || st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errInvalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) != st.Size() {
		return nil, errInvalid
	}
	return b, nil
}

func guestHome(base *os.Root, platform string) (*os.Root, error) {
	prefix := "files/apple/"
	if platform == "windows" {
		prefix = "files/windows/"
	}
	switch platform {
	case "windows":
		return openDir(base, prefix+"rootfs/Users/user/Downloads")
	case "macos":
		return openDir(base, prefix+"mac/root/Users/darwin/Downloads")
	case "ipados":
		prefix += "pad/"
	case "ios":
	default:
		return nil, errInvalid
	}
	groups, e := openDir(base, prefix+"root/private/var/mobile/Containers/Shared/AppGroup")
	if e != nil {
		return nil, e
	}
	defer groups.Close()
	entries, e := groups.Open(".")
	if e != nil {
		return nil, e
	}
	defer entries.Close()
	names, e := entries.Readdirnames(-1)
	if e != nil {
		return nil, e
	}
	for _, name := range names {
		group, e := openDir(groups, name)
		if e != nil {
			continue
		}
		meta, e := readRegular(group, ".com.apple.mobile_container_manager.metadata.plist", 1<<20)
		if e == nil && bytes.Contains(meta, []byte("group.com.apple.FileProvider.LocalStorage")) {
			storage, err := openDir(group, "File Provider Storage")
			group.Close()
			return storage, err
		}
		group.Close()
	}
	return nil, errInvalid
}

// Exchange only operates inside a single guest’s dedicated transfer directory.
func Exchange(root string, args []string, in io.Reader, out io.Writer) error {
	return ExchangeUntil(root, args, in, out, nil)
}

// ExchangeUntil also checks a console grant immediately before publishing uploads.
func ExchangeUntil(root string, args []string, in io.Reader, out io.Writer, done <-chan struct{}) error {
	if len(args) != 3 || !validName.MatchString(args[2]) {
		return errInvalid
	}
	base, e := os.OpenRoot(root)
	if e != nil {
		return e
	}
	defer base.Close()
	home, e := guestHome(base, args[0])
	if e != nil {
		return e
	}
	defer home.Close()
	if e = home.Mkdir("DroidVE", 0700); e != nil && !os.IsExist(e) {
		return e
	}
	d, e := openDir(home, "DroidVE")
	if e != nil {
		return e
	}
	defer d.Close()
	name := args[2]
	switch args[1] {
	case "list":
		dir, e := d.Open(".")
		if e != nil {
			return e
		}
		defer dir.Close()
		files, e := dir.ReadDir(-1)
		if e != nil {
			return e
		}
		names := []string{}
		for _, f := range files {
			if st, err := f.Info(); err == nil && st.Mode().IsRegular() && st.Size() <= Limit && validName.MatchString(f.Name()) {
				names = append(names, f.Name())
			}
		}
		return json.NewEncoder(out).Encode(names)
	case "get":
		data, e := readRegular(d, name, Limit)
		if e != nil {
			return e
		}
		_, e = out.Write(data)
		return e
	case "put":
		return publishUpload(d, name, in, out, done)
	}
	return errInvalid
}

// A staged file cannot be addressed by the exchange API. Use an atomic
// no-replace operation on local guest storage, even with concurrent writers.
func publishUpload(d *os.Root, name string, in io.Reader, out io.Writer, done <-chan struct{}) error {
	stage := ".upload-" + rand.Text()
	f, err := d.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer d.Remove(stage)
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(in, Limit+1))
	if size > Limit {
		err = errInvalid
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	dir, err := d.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	select {
	case <-done:
		return errInvalid
	default:
	}
	if err = publishExclusive(d, int(dir.Fd()), stage, name); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%x", hash.Sum(nil))
	return err
}
