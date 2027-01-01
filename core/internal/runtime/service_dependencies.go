package runtime

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

// Legacy installations only recorded ports. Restores record both local IDs
// so a recycled port cannot silently reconnect a copy to a different database.
func (a *PocketLinuxAdapter) checkServiceDependencies(spec protocol.InstanceSpec) error {
	type binding struct{ id, kind, field string }
	var targets []binding
	if spec.Appliance == "open-webui" && spec.ModelID != "" {
		targets = []binding{{spec.ModelID, "llama-cpp", "DVE_MODEL_PORT"}}
	} else if spec.Appliance == "immich" && (spec.PostgresID != "" || spec.RedisID != "") {
		targets = []binding{{spec.PostgresID, "postgresql", "DVE_PG_PORT"}, {spec.RedisID, "redis", "DVE_REDIS_PORT"}}
	} else {
		return nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, dep := range targets {
		service := a.instances[dep.id]
		if service == nil {
			return fmt.Errorf("selected %s instance is missing. Restore the application with the correct dependencies", dep.kind)
		}
		service.mu.Lock()
		target := service.spec
		running := service.status == protocol.StateRunning && !service.archiving
		service.mu.Unlock()
		if target.Appliance != dep.kind || len(target.Ports) != 1 || strconv.Itoa(target.Ports[0].Guest) != spec.Env[dep.field] {
			return fmt.Errorf("selected %s instance or port changed. Review the restored connections", dep.kind)
		}
		if !running {
			return fmt.Errorf("start %s before starting the dependent application", target.Name)
		}
	}
	return nil
}

// CheckServiceConsumers runs before interactive lifecycle changes, including proxy teardown.
func (a *PocketLinuxAdapter) CheckServiceConsumers(id string) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, mi := range a.instances {
		mi.mu.Lock()
		spec := mi.spec
		active := mi.status == protocol.StateCreating || mi.status == protocol.StateRunning || mi.status == protocol.StateStarting || mi.status == protocol.StateStopping
		mi.mu.Unlock()
		if id != "" && active && ((spec.Appliance == "immich" && (spec.PostgresID == id || spec.RedisID == id)) || (spec.Appliance == "open-webui" && spec.ModelID == id)) {
			return fmt.Errorf("stop %s before changing its dependency", spec.Name)
		}
	}
	return nil
}

// Called while holding the worker inventory lock.
func (a *PocketLinuxAdapter) bindModel(spec *protocol.InstanceSpec, id string) error {
	port, err := a.dependencyPort(id, "llama-cpp")
	if err != nil {
		return err
	}
	spec.ModelID = id
	spec.Env["DVE_MODEL_PORT"] = strconv.Itoa(port)
	return nil
}

// WaitServicePorts bounds the entire cold-start wait. Only probe numeric
// loopback ports. Binding identity is checked separately before and after.
func WaitServicePorts(ctx context.Context, spec protocol.InstanceSpec) error {
	type endpoint struct{ key, name string }
	var endpoints []endpoint
	switch spec.Appliance {
	case "immich":
		endpoints = []endpoint{{"DVE_PG_PORT", "PostgreSQL"}, {"DVE_REDIS_PORT", "Redis"}}
	case "open-webui":
		if spec.ModelID != "" {
			endpoints = []endpoint{{"DVE_MODEL_PORT", "llama.cpp"}}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dialer := net.Dialer{Timeout: time.Second}
	for _, ep := range endpoints {
		value := spec.Env[ep.key]
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != value {
			return fmt.Errorf("check the saved %s port before starting this app", ep.name)
		}
		for {
			conn, err := dialer.DialContext(ctx, "tcp4", "127.0.0.1:"+value)
			if err == nil {
				conn.Close()
				break
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s is unavailable. Check the service and retry starting this app: %w", ep.name, ctx.Err())
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	return ctx.Err()
}
