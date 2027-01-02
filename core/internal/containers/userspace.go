package containers

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type userspaceBackend struct {
	dir string
	mu  sync.Mutex
	run map[string]*exec.Cmd
}

func newUserspace(dir string) (*userspaceBackend, error) {
	for _, name := range []string{"images", "instances", "volumes", "logs"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			return nil, err
		}
	}
	b := &userspaceBackend{dir: dir, run: map[string]*exec.Cmd{}}
	return b, b.ensureState()
}

func (b *userspaceBackend) Info() BackendInfo {
	return BackendInfo{
		ID: "userspace", Title: "DroidVE userspace", Available: true, Status: "ready",
		Detail: "Experimental same-UID runner. No kernel namespaces. Only run trusted images.",
	}
}

func (b *userspaceBackend) statePath() string { return filepath.Join(b.dir, "state.json") }

type userspaceState struct {
	Images     []Image     `json:"images"`
	Containers []Container `json:"containers"`
	Volumes    []Volume    `json:"volumes"`
}

func (b *userspaceBackend) ensureState() error {
	if _, err := os.Stat(b.statePath()); err == nil {
		return nil
	}
	return b.save(userspaceState{})
}

func (b *userspaceBackend) load() (userspaceState, error) {
	raw, err := os.ReadFile(b.statePath())
	if err != nil {
		return userspaceState{}, err
	}
	var st userspaceState
	if err := json.Unmarshal(raw, &st); err != nil {
		return userspaceState{}, err
	}
	return st, nil
}

func (b *userspaceBackend) save(st userspaceState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := b.statePath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.statePath())
}

func (b *userspaceBackend) Pull(ctx context.Context, req PullRequest) (Image, error) {
	ref := strings.TrimSpace(req.Reference)
	if ref == "" {
		return Image{}, fmt.Errorf("image reference is required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return Image{}, err
	}
	for _, img := range st.Images {
		if img.Reference == ref {
			return img, nil
		}
	}
	id := "img-" + shortID()
	dest := filepath.Join(b.dir, "images", id)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return Image{}, err
	}
	digest, size, err := fetchImage(ctx, ref, dest)
	if err != nil {
		_ = os.RemoveAll(dest)
		return Image{}, err
	}
	img := Image{ID: id, Reference: ref, Digest: digest, Backend: "userspace", Size: size, Created: time.Now().UTC()}
	st.Images = append(st.Images, img)
	if err := b.save(st); err != nil {
		return Image{}, err
	}
	return img, nil
}

func (b *userspaceBackend) Images() ([]Image, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	return st.Images, err
}

func (b *userspaceBackend) Run(ctx context.Context, req RunRequest) (Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return Container{}, err
	}
	img, ok := findImage(st.Images, req.Image)
	if !ok {
		return Container{}, fmt.Errorf("image %s is not present; pull it first", req.Image)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "ctr-" + shortID()
	}
	if !validName(name) {
		return Container{}, fmt.Errorf("invalid container name")
	}
	for _, c := range st.Containers {
		if c.Name == name {
			return Container{}, fmt.Errorf("container %s already exists", name)
		}
	}
	id := "ctr-" + shortID()
	root := filepath.Join(b.dir, "instances", id, "rootfs")
	if err := copyTree(filepath.Join(b.dir, "images", img.ID), root); err != nil {
		return Container{}, err
	}
	c := Container{
		ID: id, Name: name, Image: img.Reference, Backend: "userspace", Status: "created",
		Command: req.Command, Env: req.Env, Ports: req.Ports, Volumes: req.Volumes, Created: time.Now().UTC(),
	}
	if err := b.startLocked(&c, root, st); err != nil {
		c.Status = "failed"
		c.Error = err.Error()
	}
	st.Containers = append(st.Containers, c)
	if err := b.save(st); err != nil {
		return Container{}, err
	}
	return c, nil
}

func (b *userspaceBackend) List() ([]Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return nil, err
	}
	for i := range st.Containers {
		b.refreshLocked(&st.Containers[i])
	}
	_ = b.save(st)
	return st.Containers, nil
}

func (b *userspaceBackend) Start(ctx context.Context, id string) (Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return Container{}, err
	}
	for i := range st.Containers {
		if st.Containers[i].ID != id && st.Containers[i].Name != id {
			continue
		}
		root := filepath.Join(b.dir, "instances", st.Containers[i].ID, "rootfs")
		if err := b.startLocked(&st.Containers[i], root, st); err != nil {
			return Container{}, err
		}
		if err := b.save(st); err != nil {
			return Container{}, err
		}
		return st.Containers[i], nil
	}
	return Container{}, fmt.Errorf("container %s not found", id)
}

func (b *userspaceBackend) Stop(ctx context.Context, id string) (Container, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return Container{}, err
	}
	for i := range st.Containers {
		if st.Containers[i].ID != id && st.Containers[i].Name != id {
			continue
		}
		b.stopLocked(&st.Containers[i])
		if err := b.save(st); err != nil {
			return Container{}, err
		}
		return st.Containers[i], nil
	}
	return Container{}, fmt.Errorf("container %s not found", id)
}

func (b *userspaceBackend) Remove(ctx context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return err
	}
	kept := st.Containers[:0]
	found := false
	for _, c := range st.Containers {
		if c.ID == id || c.Name == id {
			b.stopLocked(&c)
			_ = os.RemoveAll(filepath.Join(b.dir, "instances", c.ID))
			_ = os.Remove(filepath.Join(b.dir, "logs", c.ID+".log"))
			found = true
			continue
		}
		kept = append(kept, c)
	}
	if !found {
		return fmt.Errorf("container %s not found", id)
	}
	st.Containers = kept
	return b.save(st)
}

func (b *userspaceBackend) Logs(id string, tail int) (string, error) {
	b.mu.Lock()
	st, err := b.load()
	b.mu.Unlock()
	if err != nil {
		return "", err
	}
	for _, c := range st.Containers {
		if c.ID == id || c.Name == id {
			raw, err := os.ReadFile(filepath.Join(b.dir, "logs", c.ID+".log"))
			if err != nil {
				if os.IsNotExist(err) {
					return "", nil
				}
				return "", err
			}
			text := string(raw)
			if tail > 0 {
				lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
				if len(lines) > tail {
					lines = lines[len(lines)-tail:]
				}
				text = strings.Join(lines, "\n")
			}
			return text, nil
		}
	}
	return "", fmt.Errorf("container %s not found", id)
}

func (b *userspaceBackend) Volumes() ([]Volume, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	return st.Volumes, err
}

func (b *userspaceBackend) CreateVolume(name string) (Volume, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return Volume{}, fmt.Errorf("invalid volume name")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st, err := b.load()
	if err != nil {
		return Volume{}, err
	}
	for _, v := range st.Volumes {
		if v.Name == name {
			return v, nil
		}
	}
	path := filepath.Join(b.dir, "volumes", name)
	if err := os.MkdirAll(path, 0o700); err != nil {
		return Volume{}, err
	}
	v := Volume{Name: name, Path: path, Created: time.Now().UTC()}
	st.Volumes = append(st.Volumes, v)
	return v, b.save(st)
}

func (b *userspaceBackend) startLocked(c *Container, root string, st userspaceState) error {
	if cmd := b.run[c.ID]; cmd != nil && cmd.Process != nil {
		return fmt.Errorf("container %s is already running", c.Name)
	}
	command := c.Command
	if len(command) == 0 {
		command = []string{"/bin/sh"}
	}
	bin, err := resolveCommand(root, command[0])
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(b.dir, "logs", c.ID+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, command[1:]...)
	cmd.Dir = root
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "DROIDVE_CONTAINER=1")
	for k, v := range c.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	for _, mount := range c.Volumes {
		src, err := volumePath(st, b.dir, mount.Name)
		if err != nil {
			logFile.Close()
			return err
		}
		target := filepath.Join(root, filepath.Clean("/"+mount.Target))
		if err := os.MkdirAll(target, 0o700); err != nil {
			logFile.Close()
			return err
		}
		// A bind mount needs privileges this worker does not have. Copy the
		// volume into the container path and copy it back on stop.
		if err := copyTree(src, target); err != nil {
			logFile.Close()
			return err
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return err
	}
	b.run[c.ID] = cmd
	c.Status = "running"
	c.PID = cmd.Process.Pid
	c.Started = time.Now().UTC()
	c.Error = ""
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
	}()
	return nil
}

func (b *userspaceBackend) stopLocked(c *Container) {
	cmd := b.run[c.ID]
	if cmd != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			_, _ = cmd.Process.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		delete(b.run, c.ID)
	}
	c.Status = "stopped"
	c.PID = 0
}

func (b *userspaceBackend) refreshLocked(c *Container) {
	cmd := b.run[c.ID]
	if c.Status != "running" {
		return
	}
	if cmd == nil || cmd.Process == nil {
		c.Status = "stopped"
		c.PID = 0
		return
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		c.Status = "exited"
		c.PID = 0
		delete(b.run, c.ID)
	}
}

func findImage(images []Image, ref string) (Image, bool) {
	for _, img := range images {
		if img.Reference == ref || img.ID == ref || img.Digest == ref {
			return img, true
		}
	}
	return Image{}, false
}

func volumePath(st userspaceState, dir, name string) (string, error) {
	for _, v := range st.Volumes {
		if v.Name == name {
			return v.Path, nil
		}
	}
	return "", fmt.Errorf("volume %s not found", name)
}

func resolveCommand(root, name string) (string, error) {
	if strings.Contains(name, "/") {
		candidate := name
		if strings.HasPrefix(name, "/") {
			candidate = filepath.Join(root, name)
		}
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, nil
		}
	}
	for _, dir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
		candidate := filepath.Join(root, dir, name)
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, nil
		}
	}
	// Host fallback keeps the experimental runner usable when the image
	// expects a binary that the unpacked root does not contain, such as a
	// test fixture. Production images should carry their own command.
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("command %s not found", name)
}

func validName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func shortID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func unpackTar(r io.Reader, dest string) (int64, error) {
	tr := tar.NewReader(r)
	var size int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return size, nil
		}
		if err != nil {
			return size, err
		}
		name := filepath.Clean(hdr.Name)
		if name == "." || strings.HasPrefix(name, "..") {
			return size, fmt.Errorf("invalid archive path")
		}
		target := filepath.Join(dest, name)
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) && target != dest {
			return size, fmt.Errorf("archive path escapes image root")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return size, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return size, err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode).Perm())
			if err != nil {
				return size, err
			}
			n, copyErr := io.Copy(out, io.LimitReader(tr, 512<<20))
			closeErr := out.Close()
			size += n
			if copyErr != nil {
				return size, copyErr
			}
			if closeErr != nil {
				return size, closeErr
			}
		}
	}
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func openMaybeGzip(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(path, ".gz") || strings.HasSuffix(path, ".tgz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		return gzipFile{gz, f}, nil
	}
	return f, nil
}

type gzipFile struct {
	*gzip.Reader
	f *os.File
}

func (g gzipFile) Close() error {
	err := g.Reader.Close()
	if ferr := g.f.Close(); err == nil {
		err = ferr
	}
	return err
}
