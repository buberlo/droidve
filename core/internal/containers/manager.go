package containers

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Manager owns container state for one worker and dispatches to a backend.
type Manager struct {
	dir      string
	mu       sync.Mutex
	backends map[string]Backend
	order    []string
}

// Backend is a pluggable container engine.
type Backend interface {
	Info() BackendInfo
	Pull(ctx context.Context, req PullRequest) (Image, error)
	Images() ([]Image, error)
	Run(ctx context.Context, req RunRequest) (Container, error)
	List() ([]Container, error)
	Start(ctx context.Context, id string) (Container, error)
	Stop(ctx context.Context, id string) (Container, error)
	Remove(ctx context.Context, id string) error
	Logs(id string, tail int) (string, error)
	Volumes() ([]Volume, error)
	CreateVolume(name string) (Volume, error)
}

// Open prepares the container directory and registers the built-in backends.
func Open(dataDir string) (*Manager, error) {
	dir := filepath.Join(dataDir, "containers")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{dir: dir, backends: map[string]Backend{}}
	userspace, err := newUserspace(dir)
	if err != nil {
		return nil, err
	}
	m.add(userspace)
	m.add(newCLI("docker", "Docker", "docker"))
	m.add(newCLI("podman", "Podman", "podman"))
	m.add(newModule(dir, moduleSpec{
		ID: "podroid", Title: "Podroid", License: "GPL-2.0-only",
		Missing: "Podroid is a separate GPL-2.0-only process. Start its module socket before use. The tested Astra has no KVM; the UML path still needs a device run.",
	}, func() (bool, string) {
		if kvmPresent() || umlKernelPresent() {
			return true, ""
		}
		return false, "Podroid needs KVM or the packaged UML kernel, and a separate module process. Neither guest kernel path is available here."
	}))
	m.add(newModule(dir, moduleSpec{
		ID: "rosetta", Title: "Rosetta / ASL", License: "AGPL-3.0",
		Missing: "Rosetta stays a separate AGPL-3.0 process with its own source offer. Its module socket is not present. Astra testing is still required.",
	}, nil))
	m.add(newModule(dir, moduleSpec{
		ID: "linxr", Title: "Linxr / k3s", License: "GPL-3.0",
		Missing: "Linxr k3s needs a cgroup-capable guest kernel and a separate module process.",
	}, func() (bool, string) {
		if cgroupV2Present() || umlKernelPresent() {
			return true, ""
		}
		return false, "No cgroup v2 host or packaged UML kernel was detected. k3s stays unavailable until that guest kernel is present."
	}))
	return m, nil
}

func (m *Manager) add(b Backend) {
	info := b.Info()
	m.backends[info.ID] = b
	m.order = append(m.order, info.ID)
}

func (m *Manager) backend(id string) (Backend, error) {
	if id == "" {
		id = "userspace"
	}
	b, ok := m.backends[id]
	if !ok {
		return nil, fmt.Errorf("unknown container backend %q", id)
	}
	if !b.Info().Available {
		return nil, fmt.Errorf("%s", b.Info().Detail)
	}
	return b, nil
}

// Backends lists every registered engine, including unavailable ones.
func (m *Manager) Backends() []BackendInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]BackendInfo, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.backends[id].Info())
	}
	return out
}

func (m *Manager) Pull(ctx context.Context, req PullRequest) (Image, error) {
	b, err := m.backend(req.Backend)
	if err != nil {
		return Image{}, err
	}
	return b.Pull(ctx, req)
}

func (m *Manager) Images(backend string) ([]Image, error) {
	if backend != "" {
		b, err := m.backend(backend)
		if err != nil {
			return nil, err
		}
		return b.Images()
	}
	var out []Image
	for _, id := range m.order {
		b := m.backends[id]
		if !b.Info().Available {
			continue
		}
		images, err := b.Images()
		if err != nil {
			return nil, err
		}
		out = append(out, images...)
	}
	return out, nil
}

func (m *Manager) Run(ctx context.Context, req RunRequest) (Container, error) {
	b, err := m.backend(req.Backend)
	if err != nil {
		return Container{}, err
	}
	return b.Run(ctx, req)
}

func (m *Manager) List() ([]Container, error) {
	var out []Container
	for _, id := range m.order {
		b := m.backends[id]
		if !b.Info().Available {
			continue
		}
		items, err := b.List()
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

func (m *Manager) Start(ctx context.Context, id string) (Container, error) {
	c, b, err := m.lookup(id)
	if err != nil {
		return Container{}, err
	}
	_ = c
	return b.Start(ctx, id)
}

func (m *Manager) Stop(ctx context.Context, id string) (Container, error) {
	_, b, err := m.lookup(id)
	if err != nil {
		return Container{}, err
	}
	return b.Stop(ctx, id)
}

func (m *Manager) Remove(ctx context.Context, id string) error {
	_, b, err := m.lookup(id)
	if err != nil {
		return err
	}
	return b.Remove(ctx, id)
}

func (m *Manager) Logs(id string, tail int) (string, error) {
	_, b, err := m.lookup(id)
	if err != nil {
		return "", err
	}
	return b.Logs(id, tail)
}

func (m *Manager) Volumes() ([]Volume, error) {
	b, err := m.backend("userspace")
	if err != nil {
		return nil, err
	}
	return b.Volumes()
}

func (m *Manager) CreateVolume(name string) (Volume, error) {
	b, err := m.backend("userspace")
	if err != nil {
		return Volume{}, err
	}
	return b.CreateVolume(name)
}

func (m *Manager) Compose(ctx context.Context, req ComposeRequest) ([]Container, error) {
	runs, err := parseCompose(req.YAML)
	if err != nil {
		return nil, err
	}
	var out []Container
	for _, run := range runs {
		if run.Backend == "" {
			run.Backend = req.Backend
		}
		if _, err := m.Pull(ctx, PullRequest{Reference: run.Image, Backend: run.Backend}); err != nil {
			return out, err
		}
		c, err := m.Run(ctx, run)
		if err != nil {
			return out, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (m *Manager) lookup(id string) (Container, Backend, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Container{}, nil, fmt.Errorf("container id is required")
	}
	for _, backendID := range m.order {
		b := m.backends[backendID]
		if !b.Info().Available {
			continue
		}
		items, err := b.List()
		if err != nil {
			return Container{}, nil, err
		}
		for _, c := range items {
			if c.ID == id || c.Name == id {
				return c, b, nil
			}
		}
	}
	return Container{}, nil, fmt.Errorf("container %s not found", id)
}
