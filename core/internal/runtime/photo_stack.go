package runtime

import (
	"crypto/rand"
	"fmt"
	"strconv"

	"github.com/buberlo/droidve/internal/protocol"
)

// Build a clean catalog spec for each service. In particular don't propagate
// caller-supplied commands, mounts or environment into credential setup.
func PlanPhotoStack(request protocol.InstanceSpec, existing []protocol.InstanceInfo, free int) ([]protocol.InstanceSpec, error) {
	catalog := protocol.ServicePackages["immich"].Manifest()
	if request.RootfsSource != catalog.Image.URL || request.Appliance != "immich" || request.Adapter != AdapterPocketLinux || request.Arch != "arm64" || len(request.Ports) != 1 || request.Ports[0].Guest < 1024 || request.Ports[0].Guest > 65535 || request.Ports[0].LAN != 0 || len(request.Command) != 1 || request.Command[0] != protocol.ServiceStart || request.RootfsSHA256 != catalog.Image.SHA256 || len(request.Volumes) != 0 {
		return nil, fmt.Errorf("automatic setup requires the standard ARM64 Immich package")
	}
	ids := []string{"postgresql", "redis", "immich"}
	var need int64
	for _, id := range ids {
		need += protocol.ServicePackages[id].InstallFreeMiB()
	}
	if free > 0 && int64(free) < need {
		return nil, fmt.Errorf("Immich with dedicated databases requires %d MiB free", need)
	}
	for _, g := range existing {
		if g.ID == request.ID && request.ID != "" {
			return nil, fmt.Errorf("guest ID already exists")
		}
	}
	if err := servicePreflight(request, existing, free); err != nil {
		return nil, err
	}
	reserved := append([]protocol.InstanceInfo{}, existing...)
	reserved = append(reserved, protocol.InstanceInfo{Ports: request.Ports, Name: request.Name})
	var stack []protocol.InstanceSpec
	for _, id := range ids {
		pkg := protocol.ServicePackages[id]
		app := pkg.Manifest()
		s := protocol.InstanceSpec{Name: request.Name + "-" + id, Appliance: id, Adapter: AdapterPocketLinux, Arch: "arm64", Fakeroot: app.EffectiveFakeroot(), RootfsSource: app.Image.URL, RootfsSHA256: app.Image.SHA256, Command: app.Start.Command, WorkDir: app.Start.WorkDir, Env: app.Start.Env, Ports: app.Ports, AutoStart: request.AutoStart, MemoryTargetMiB: app.Resources.MemoryTargetMiB}
		if id == "immich" {
			if request.MemoryTargetMiB > 0 {
				s.MemoryTargetMiB = request.MemoryTargetMiB
			}
			s.ID = request.ID
			s.Name = request.Name
			s.Ports[0].Guest = request.Ports[0].Guest
			s.Env["DVE_INITIAL_PASSWORD"] = stack[0].Env["DVE_INITIAL_PASSWORD"]
			s.Env["DVE_REDIS_PASSWORD"] = stack[1].Env["DVE_INITIAL_PASSWORD"]
			s.Env["DVE_PG_PORT"] = stack[0].Env["DVE_HTTP_PORT"]
			s.Env["DVE_REDIS_PORT"] = stack[1].Env["DVE_HTTP_PORT"]
		} else {
			for servicePreflight(s, reserved, free) != nil {
				s.Ports[0].Guest++
				if s.Ports[0].Guest >= pkg.Port+128 {
					return nil, fmt.Errorf("no free local port for %s", id)
				}
			}
			s.Env["DVE_INITIAL_PASSWORD"] = rand.Text()
			if id == "postgresql" {
				s.Env["DVE_PHOTO_DB"] = "yes"
			}
			reserved = append(reserved, protocol.InstanceInfo{Name: s.Name, Ports: s.Ports})
		}
		s.Env["DVE_HTTP_PORT"] = strconv.Itoa(s.Ports[0].Guest)
		stack = append(stack, s)
	}
	return stack, nil
}

func checkPhotoMemory(stack []protocol.InstanceSpec, metrics protocol.HostMetrics) error {
	if metrics.RAMTotalMB <= 0 {
		return nil
	}
	remaining := metrics.RAMTotalMB - metrics.RAMUsedMB
	for _, service := range stack {
		if service.MemoryTargetMiB > remaining {
			return fmt.Errorf("combined Immich and database targets exceed available RAM (%d MiB)", metrics.RAMTotalMB-metrics.RAMUsedMB)
		}
		remaining -= service.MemoryTargetMiB
	}
	return nil
}

func (a *PocketLinuxAdapter) PhotoPlan(spec protocol.InstanceSpec) ([]protocol.InstanceSpec, error) {
	metrics := CollectHostMetrics(a.cfg.DataDir)
	stack, err := PlanPhotoStack(spec, a.List(), metrics.DiskFreeMB)
	if err != nil {
		return nil, err
	}
	if err = checkPhotoMemory(stack, metrics); err != nil {
		return nil, err
	}
	return stack, nil
}
