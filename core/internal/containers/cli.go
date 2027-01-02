package containers

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type cliBackend struct {
	id, title, bin string
}

func newCLI(id, title, bin string) Backend {
	return &cliBackend{id: id, title: title, bin: bin}
}

func (b *cliBackend) Info() BackendInfo {
	if _, err := exec.LookPath(b.bin); err != nil {
		return BackendInfo{ID: b.id, Title: b.title, Available: false, Status: "unavailable", Detail: b.bin + " is not installed on this worker."}
	}
	return BackendInfo{ID: b.id, Title: b.title, Available: true, Status: "ready", Detail: "Uses the local " + b.bin + " engine."}
}

func (b *cliBackend) Pull(ctx context.Context, req PullRequest) (Image, error) {
	if err := b.run(ctx, "pull", req.Reference); err != nil {
		return Image{}, err
	}
	return Image{ID: req.Reference, Reference: req.Reference, Backend: b.id, Created: time.Now().UTC()}, nil
}

func (b *cliBackend) Images() ([]Image, error) {
	out, err := b.output(context.Background(), "images", "--format", "{{.ID}} {{.Repository}}:{{.Tag}}")
	if err != nil {
		return nil, err
	}
	var images []Image
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		id, ref, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		images = append(images, Image{ID: id, Reference: ref, Backend: b.id})
	}
	return images, nil
}

func (b *cliBackend) Run(ctx context.Context, req RunRequest) (Container, error) {
	args := []string{"run", "-d", "--name", req.Name}
	for _, p := range req.Ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		args = append(args, "-p", fmt.Sprintf("%d:%d/%s", p.Host, p.Guest, proto))
	}
	for _, v := range req.Volumes {
		args = append(args, "-v", v.Name+":"+v.Target)
	}
	for k, v := range req.Env {
		args = append(args, "-e", k+"="+v)
	}
	args = append(args, req.Image)
	args = append(args, req.Command...)
	id, err := b.output(ctx, args...)
	if err != nil {
		return Container{}, err
	}
	return Container{ID: strings.TrimSpace(id), Name: req.Name, Image: req.Image, Backend: b.id, Status: "running", Command: req.Command, Ports: req.Ports, Volumes: req.Volumes, Created: time.Now().UTC()}, nil
}

func (b *cliBackend) List() ([]Container, error) {
	out, err := b.output(context.Background(), "ps", "-a", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var items []Container
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var row struct {
			ID, Names, Image, State string
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue
		}
		status := "stopped"
		if strings.EqualFold(row.State, "running") {
			status = "running"
		}
		items = append(items, Container{ID: row.ID, Name: row.Names, Image: row.Image, Backend: b.id, Status: status})
	}
	return items, nil
}

func (b *cliBackend) Start(ctx context.Context, id string) (Container, error) {
	if err := b.run(ctx, "start", id); err != nil {
		return Container{}, err
	}
	return Container{ID: id, Backend: b.id, Status: "running"}, nil
}

func (b *cliBackend) Stop(ctx context.Context, id string) (Container, error) {
	if err := b.run(ctx, "stop", id); err != nil {
		return Container{}, err
	}
	return Container{ID: id, Backend: b.id, Status: "stopped"}, nil
}

func (b *cliBackend) Remove(ctx context.Context, id string) error {
	return b.run(ctx, "rm", "-f", id)
}

func (b *cliBackend) Logs(id string, tail int) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	return b.output(context.Background(), "logs", "--tail", fmt.Sprintf("%d", tail), id)
}

func (b *cliBackend) Volumes() ([]Volume, error) {
	out, err := b.output(context.Background(), "volume", "ls", "--format", "{{.Name}}")
	if err != nil {
		return nil, err
	}
	var vols []Volume
	for _, name := range strings.Split(strings.TrimSpace(out), "\n") {
		if name != "" {
			vols = append(vols, Volume{Name: name})
		}
	}
	return vols, nil
}

func (b *cliBackend) CreateVolume(name string) (Volume, error) {
	if err := b.run(context.Background(), "volume", "create", name); err != nil {
		return Volume{}, err
	}
	return Volume{Name: name, Created: time.Now().UTC()}, nil
}

func (b *cliBackend) run(ctx context.Context, args ...string) error {
	_, err := b.output(ctx, args...)
	return err
}

func (b *cliBackend) output(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, b.bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
