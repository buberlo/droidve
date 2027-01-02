package containers

import "time"

// BackendInfo describes one pluggable container engine.
type BackendInfo struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Available bool   `json:"available"`
	Status    string `json:"status"`
	Detail    string `json:"detail"`
}

// Image is a pulled or imported container root filesystem.
type Image struct {
	ID        string    `json:"id"`
	Reference string    `json:"reference"`
	Digest    string    `json:"digest,omitempty"`
	Backend   string    `json:"backend"`
	Size      int64     `json:"size"`
	Created   time.Time `json:"created"`
}

// PortMap publishes a container port on the worker.
type PortMap struct {
	Host     int    `json:"host"`
	Guest    int    `json:"guest"`
	Protocol string `json:"protocol,omitempty"`
}

// VolumeMount binds a named volume into a container.
type VolumeMount struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

// Volume is a named directory owned by the container manager.
type Volume struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Created time.Time `json:"created"`
}

// Container is one managed workload.
type Container struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	Backend string            `json:"backend"`
	Status  string            `json:"status"`
	Command []string          `json:"command,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Ports   []PortMap         `json:"ports,omitempty"`
	Volumes []VolumeMount     `json:"volumes,omitempty"`
	Created time.Time         `json:"created"`
	Started time.Time         `json:"started,omitempty"`
	PID     int               `json:"pid,omitempty"`
	Error   string            `json:"error,omitempty"`
}

// PullRequest fetches an image for a backend.
type PullRequest struct {
	Reference string `json:"reference"`
	Backend   string `json:"backend,omitempty"`
}

// RunRequest creates and starts a container.
type RunRequest struct {
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	Backend string            `json:"backend,omitempty"`
	Command []string          `json:"command,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Ports   []PortMap         `json:"ports,omitempty"`
	Volumes []VolumeMount     `json:"volumes,omitempty"`
}

// ComposeRequest applies a small Compose subset.
type ComposeRequest struct {
	Backend string `json:"backend,omitempty"`
	YAML    string `json:"yaml"`
}

// IDRequest names one container.
type IDRequest struct {
	ID string `json:"id"`
}

// LogsRequest asks for recent container output.
type LogsRequest struct {
	ID   string `json:"id"`
	Tail int    `json:"tail,omitempty"`
}

// VolumeRequest creates a named volume.
type VolumeRequest struct {
	Name string `json:"name"`
}
