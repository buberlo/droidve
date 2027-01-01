package agent

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/runtime"
)

// Start standalone services before clients. Never enable a dependency that
// the operator left disabled. Preserve inventory order within each group.
func startupOrder(instances []protocol.InstanceInfo) []protocol.InstanceInfo {
	var services, clients []protocol.InstanceInfo
	for _, g := range instances {
		if !g.AutoStart || g.Adapter != runtime.AdapterPocketLinux {
			continue
		}
		switch g.Appliance {
		case "immich", "open-webui":
			clients = append(clients, g)
		default:
			services = append(services, g)
		}
	}
	return append(services, clients...)
}

func waitPhotoPorts(ctx context.Context, g protocol.InstanceInfo) error {
	return runtime.WaitServicePorts(ctx, protocol.InstanceSpec{Appliance: g.Appliance, Env: g.Env})
}

// A newly initialized PostgreSQL briefly listens during pgvector setup.
// Wait for the final listener before downloading another service.
func waitNewDatabase(ctx context.Context, created protocol.InstanceInfo, get func(string) (protocol.InstanceInfo, bool)) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	dialer := net.Dialer{Timeout: time.Second}
	for {
		current, ok := get(created.ID)
		if !ok || !current.CreatedAt.Equal(created.CreatedAt) || current.Appliance != created.Appliance || len(current.Ports) != 1 {
			return fmt.Errorf("Immich setup stopped because %s changed", created.Appliance)
		}
		if current.Status != protocol.StateRunning && current.Status != protocol.StateStarting {
			return fmt.Errorf("Immich setup failed while starting %s (%s)", created.Appliance, current.Status)
		}
		ready := current.Status == protocol.StateRunning
		if ready && current.Appliance == "postgresql" {
			_, err := os.Stat(filepath.Join(current.RootfsPath, "var/lib/postgresql/.photo-db"))
			ready = err == nil
		}
		if ready {
			conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(current.Ports[0].Guest)))
			if err == nil {
				conn.Close()
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for Immich %s: %w", created.Appliance, ctx.Err())
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (a *Agent) createPhotoStack(ctx context.Context, spec protocol.InstanceSpec) (result protocol.InstanceInfo, err error) {
	stack, err := a.adapter.PhotoPlan(spec)
	if err != nil {
		return result, err
	}
	var created []protocol.InstanceInfo
	defer func() {
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			for i := len(created) - 1; i >= 0; i-- {
				id := created[i].ID
				if e := a.adapter.RollbackPhotoDependency(cleanup, created[i]); e != nil {
					err = fmt.Errorf("%w. Review remaining dependency %s: %v", err, id, e)
				}
			}
		}
		go a.sendHeartbeat()
	}()
	for _, service := range stack[:2] {
		info, e := a.adapter.Create(ctx, service)
		if e != nil {
			return result, e
		}
		created = append(created, info)
		if _, e = a.adapter.Start(ctx, info.ID); e != nil {
			return result, e
		}
		if e = waitNewDatabase(ctx, info, a.adapter.Get); e != nil {
			return result, e
		}
	}
	photo := stack[2]
	photo.PostgresID = created[0].ID
	photo.RedisID = created[1].ID
	if e := waitPhotoPorts(ctx, protocol.InstanceInfo{Appliance: "immich", Env: photo.Env}); e != nil {
		return result, e
	}
	return a.adapter.Create(ctx, photo)
}
