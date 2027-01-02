package containers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Module sockets live under the worker data directory. A separate process
// owns the foreign engine. DroidVE only speaks this JSON line protocol.
const moduleProtocol = "droidve-container-module/v1"

type moduleRequest struct {
	Protocol string          `json:"protocol"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params,omitempty"`
}

type moduleResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type moduleSpec struct {
	ID, Title, License, Missing string
}

type moduleBackend struct {
	spec   moduleSpec
	socket string
	probe  func() (bool, string)
}

func moduleSocket(dir, id string) string {
	if env := strings.TrimSpace(os.Getenv("DROIDVE_MODULE_" + strings.ToUpper(id) + "_SOCKET")); env != "" {
		return env
	}
	return filepath.Join(dir, "modules", id+".sock")
}

func newModule(dir string, spec moduleSpec, probe func() (bool, string)) *moduleBackend {
	return &moduleBackend{spec: spec, socket: moduleSocket(dir, spec.ID), probe: probe}
}

func (b *moduleBackend) Info() BackendInfo {
	info := BackendInfo{ID: b.spec.ID, Title: b.spec.Title, Available: false, Status: "unavailable", Detail: b.spec.Missing}
	if b.probe != nil {
		if ok, detail := b.probe(); !ok {
			info.Detail = detail
			return info
		} else if detail != "" {
			info.Detail = detail
		}
	}
	if _, err := os.Stat(b.socket); err != nil {
		return info
	}
	var remote BackendInfo
	if err := b.call(context.Background(), "info", nil, &remote); err != nil {
		info.Detail = b.spec.Title + " module socket is present but did not answer: " + err.Error()
		return info
	}
	remote.ID = b.spec.ID
	remote.Title = b.spec.Title
	if remote.Status == "" {
		remote.Status = "ready"
	}
	remote.Available = true
	if remote.Detail == "" {
		remote.Detail = "Separate " + b.spec.License + " process. Not linked into DroidVE."
	}
	return remote
}

func (b *moduleBackend) Pull(ctx context.Context, req PullRequest) (Image, error) {
	var out Image
	return out, b.call(ctx, "pull", req, &out)
}
func (b *moduleBackend) Images() ([]Image, error) {
	var out []Image
	return out, b.call(context.Background(), "images", nil, &out)
}
func (b *moduleBackend) Run(ctx context.Context, req RunRequest) (Container, error) {
	var out Container
	return out, b.call(ctx, "run", req, &out)
}
func (b *moduleBackend) List() ([]Container, error) {
	var out []Container
	return out, b.call(context.Background(), "list", nil, &out)
}
func (b *moduleBackend) Start(ctx context.Context, id string) (Container, error) {
	var out Container
	return out, b.call(ctx, "start", IDRequest{ID: id}, &out)
}
func (b *moduleBackend) Stop(ctx context.Context, id string) (Container, error) {
	var out Container
	return out, b.call(ctx, "stop", IDRequest{ID: id}, &out)
}
func (b *moduleBackend) Remove(ctx context.Context, id string) error {
	return b.call(ctx, "remove", IDRequest{ID: id}, nil)
}
func (b *moduleBackend) Logs(id string, tail int) (string, error) {
	var out struct {
		Logs string `json:"logs"`
	}
	err := b.call(context.Background(), "logs", LogsRequest{ID: id, Tail: tail}, &out)
	return out.Logs, err
}
func (b *moduleBackend) Volumes() ([]Volume, error) {
	var out []Volume
	return out, b.call(context.Background(), "volumes", nil, &out)
}
func (b *moduleBackend) CreateVolume(name string) (Volume, error) {
	var out Volume
	return out, b.call(context.Background(), "create_volume", VolumeRequest{Name: name}, &out)
}

func (b *moduleBackend) call(ctx context.Context, method string, params any, out any) error {
	if method != "info" && !b.Info().Available {
		return fmt.Errorf("%s", b.Info().Detail)
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "unix", b.socket)
	if err != nil {
		return fmt.Errorf("%s module is not running: %w", b.spec.Title, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	var raw json.RawMessage
	if params != nil {
		raw, err = json.Marshal(params)
		if err != nil {
			return err
		}
	}
	enc := json.NewEncoder(conn)
	if err := enc.Encode(moduleRequest{Protocol: moduleProtocol, Method: method, Params: raw}); err != nil {
		return err
	}
	var resp moduleResponse
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return fmt.Errorf("%s", resp.Error)
	}
	if out == nil || len(resp.Result) == 0 {
		return nil
	}
	return json.Unmarshal(resp.Result, out)
}

func kvmPresent() bool {
	_, err := os.Stat("/dev/kvm")
	return err == nil
}

func cgroupV2Present() bool {
	_, err := os.Stat("/sys/fs/cgroup/cgroup.controllers")
	return err == nil
}

func umlKernelPresent() bool {
	for _, dir := range []string{os.Getenv("DROIDVE_RUNTIME_DIR"), filepath.Dir(os.Args[0])} {
		if dir == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, "libdveuml_kernel.so")); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}
