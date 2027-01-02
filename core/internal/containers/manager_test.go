package containers

import (
	"archive/tar"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUserspaceLifecycle(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "root.tar")
	writeFixtureTar(t, archive)
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	img, err := m.Pull(context.Background(), PullRequest{Reference: archive})
	if err != nil {
		t.Fatal(err)
	}
	if img.Backend != "userspace" || img.Digest == "" {
		t.Fatalf("unexpected image: %+v", img)
	}
	if _, err := m.CreateVolume("data"); err != nil {
		t.Fatal(err)
	}
	c, err := m.Run(context.Background(), RunRequest{
		Name: "demo", Image: archive, Command: []string{"/hello.sh"},
		Volumes: []VolumeMount{{Name: "data", Target: "/data"}},
		Ports:   []PortMap{{Host: 18080, Guest: 80}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != "running" {
		t.Fatalf("status %s: %s", c.Status, c.Error)
	}
	deadline := time.Now().Add(2 * time.Second)
	var logs string
	for time.Now().Before(deadline) {
		logs, err = m.Logs(c.ID, 20)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(logs, "container-ready") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(logs, "container-ready") {
		t.Fatalf("logs missing marker: %q", logs)
	}
	stopped, err := m.Stop(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Status != "stopped" {
		t.Fatalf("stop status %s", stopped.Status)
	}
	if err := m.Remove(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
	left, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("container still listed: %+v", left)
	}
}

func TestUnavailableBackendsStayListed(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]BackendInfo{}
	for _, b := range m.Backends() {
		found[b.ID] = b
	}
	for _, id := range []string{"userspace", "docker", "podman", "podroid", "rosetta", "linxr"} {
		if _, ok := found[id]; !ok {
			t.Fatalf("missing backend %s", id)
		}
	}
	if !found["userspace"].Available {
		t.Fatal("userspace backend should be available")
	}
	if found["rosetta"].Available {
		t.Fatal("rosetta must stay unavailable until its separate module answers")
	}
	if _, err := m.Pull(context.Background(), PullRequest{Reference: "alpine", Backend: "rosetta"}); err == nil {
		t.Fatal("rosetta pull should fail")
	}
}

func TestSeparateModuleBackend(t *testing.T) {
	dir := t.TempDir()
	engine, err := newUserspace(filepath.Join(dir, "engine"))
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "containers", "modules", "rosetta.sock")
	ln, err := ServeModule(socket, engine)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("DROIDVE_MODULE_ROSETTA_SOCKET", socket)
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var info BackendInfo
	for _, b := range m.Backends() {
		if b.ID == "rosetta" {
			info = b
		}
	}
	if !info.Available {
		t.Fatalf("rosetta module should answer: %s", info.Detail)
	}
	archive := filepath.Join(dir, "root.tar")
	writeFixtureTar(t, archive)
	if _, err := m.Pull(context.Background(), PullRequest{Reference: archive, Backend: "rosetta"}); err != nil {
		t.Fatal(err)
	}
	c, err := m.Run(context.Background(), RunRequest{Name: "mod", Image: archive, Backend: "rosetta", Command: []string{"/hello.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != "running" {
		t.Fatalf("module run status %s %s", c.Status, c.Error)
	}
	if _, err := m.Stop(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestComposeSubset(t *testing.T) {
	runs, err := parseCompose(`
services:
  web:
    image: alpine:3.21
    command: ["sleep", "30"]
    ports:
      - "8080:80"
    volumes:
      - data:/var/lib/data
    environment:
      MODE: test
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Image != "alpine:3.21" || runs[0].Ports[0].Host != 8080 || runs[0].Volumes[0].Name != "data" || runs[0].Env["MODE"] != "test" {
		t.Fatalf("unexpected compose parse: %+v", runs)
	}
	if _, err := parseCompose("services:\n  web:\n    build: .\n"); err == nil {
		t.Fatal("compose build should be rejected")
	}
}

func writeFixtureTar(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	body := []byte("#!/bin/sh\necho container-ready\nsleep 30\n")
	if err := tw.WriteHeader(&tar.Header{Name: "hello.sh", Mode: 0755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
