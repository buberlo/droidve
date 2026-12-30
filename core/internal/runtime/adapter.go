package runtime

import (
	"context"
	"sync"

	"github.com/buberlo/droidve/internal/protocol"
)

// ConsoleHandle represents an attached interactive console session for a guest instance.
type ConsoleHandle interface {
	SessionID() string
	Output() <-chan []byte
	Write(p []byte) error
	Resize(cols, rows uint16) error
	Close() error
}

// Adapter defines the OS-neutral interface implemented by guest runtime backends
// (PocketLinux, future PocketNT/WinDroid, Droidmony, iDroid, or host-exec fallback).
type Adapter interface {
	Name() string
	Capabilities() []string
	Create(ctx context.Context, spec protocol.InstanceSpec) (protocol.InstanceInfo, error)
	Start(ctx context.Context, id string) (protocol.InstanceInfo, error)
	Stop(ctx context.Context, id string) (protocol.InstanceInfo, error)
	Restart(ctx context.Context, id string) (protocol.InstanceInfo, error)
	Delete(ctx context.Context, id string) error
	Clone(ctx context.Context, id, newName string) (protocol.InstanceInfo, error)
	Snapshot(ctx context.Context, id, name, description string) (protocol.SnapshotInfo, error)
	ListSnapshots(ctx context.Context, id string) ([]protocol.SnapshotInfo, error)
	RestoreSnapshot(ctx context.Context, id, snapID string) (protocol.InstanceInfo, error)
	Logs(ctx context.Context, id string, tailLines int) (string, error)
	OpenConsole(ctx context.Context, id, sessionID string, cols, rows uint16) (ConsoleHandle, error)
	List() []protocol.InstanceInfo
	Get(id string) (protocol.InstanceInfo, bool)
	StopAll(ctx context.Context)
}

// RingBuffer is a thread-safe bounded byte buffer for recent console output.
type RingBuffer struct {
	mu   sync.RWMutex
	buf  []byte
	max  int
}

func NewRingBuffer(maxBytes int) *RingBuffer {
	if maxBytes <= 0 {
		maxBytes = 256 * 1024
	}
	return &RingBuffer{max: maxBytes}
}

func (r *RingBuffer) Write(p []byte) {
	if len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(p) >= r.max {
		r.buf = append([]byte(nil), p[len(p)-r.max:]...)
		return
	}
	r.buf = append(r.buf, p...)
	if len(r.buf) > r.max {
		r.buf = append([]byte(nil), r.buf[len(r.buf)-r.max:]...)
	}
}

func (r *RingBuffer) Bytes() []byte {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]byte, len(r.buf))
	copy(out, r.buf)
	return out
}

func (r *RingBuffer) Clear() {
	r.mu.Lock()
	r.buf = nil
	r.mu.Unlock()
}
