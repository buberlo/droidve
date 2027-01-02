package containers

import (
	"context"
	"fmt"
)

type unavailableBackend struct {
	info BackendInfo
}

func unavailable(id, title, detail string) Backend {
	return unavailableBackend{info: BackendInfo{
		ID: id, Title: title, Available: false, Status: "unavailable", Detail: detail,
	}}
}

func (b unavailableBackend) Info() BackendInfo { return b.info }

func (b unavailableBackend) refuse() error { return fmt.Errorf("%s", b.info.Detail) }

func (b unavailableBackend) Pull(context.Context, PullRequest) (Image, error) {
	return Image{}, b.refuse()
}
func (b unavailableBackend) Images() ([]Image, error) { return nil, b.refuse() }
func (b unavailableBackend) Run(context.Context, RunRequest) (Container, error) {
	return Container{}, b.refuse()
}
func (b unavailableBackend) List() ([]Container, error) { return nil, nil }
func (b unavailableBackend) Start(context.Context, string) (Container, error) {
	return Container{}, b.refuse()
}
func (b unavailableBackend) Stop(context.Context, string) (Container, error) {
	return Container{}, b.refuse()
}
func (b unavailableBackend) Remove(context.Context, string) error { return b.refuse() }
func (b unavailableBackend) Logs(string, int) (string, error)     { return "", b.refuse() }
func (b unavailableBackend) Volumes() ([]Volume, error)           { return nil, b.refuse() }
func (b unavailableBackend) CreateVolume(string) (Volume, error)  { return Volume{}, b.refuse() }
