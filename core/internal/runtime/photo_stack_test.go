package runtime

import (
	"github.com/buberlo/droidve/internal/protocol"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestPhotoStack(t *testing.T) {
	app := protocol.ServicePackages["immich"].Manifest()
	req := protocol.InstanceSpec{ID: "test", Name: "Photos", Appliance: "immich", AutoStart: true, Adapter: app.Runtime.Adapter, Arch: app.Runtime.Arch, Command: app.Start.Command, RootfsSource: app.Image.URL, RootfsSHA256: app.Image.SHA256, Ports: app.Ports, Env: map[string]string{"LD_PRELOAD": "unsafe"}}
	pg := protocol.ServicePackages["postgresql"].Port
	redis := protocol.ServicePackages["redis"].Port
	held := []protocol.InstanceInfo{{Name: "offline", Ports: []protocol.PortMapping{{Guest: redis, LAN: pg}}}}
	listener, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(pg+1))
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	stack, e := PlanPhotoStack(req, held, 8192)
	if e != nil {
		t.Fatal(e)
	}
	db, cache, photo := stack[0], stack[1], stack[2]
	if photo.MemoryTargetMiB != 1024 || checkPhotoMemory(stack, protocol.HostMetrics{RAMTotalMB: 4096, RAMUsedMB: 2049}) == nil || checkPhotoMemory(stack, protocol.HostMetrics{RAMTotalMB: 4096, RAMUsedMB: 2048}) != nil || checkPhotoMemory(stack, protocol.HostMetrics{}) != nil {
		t.Fatal("incorrect combined memory check")
	}
	t.Log("Combined RAM target: 2047 MiB rejected, 2048 MiB accepted")
	for _, s := range stack {
		p := s.Ports[0]
		if p.Guest == pg || p.Guest == redis || p.Guest == pg+1 || p.LAN != 0 || !s.AutoStart || s.Env["LD_PRELOAD"] != "" || s.Env["DVE_HTTP_PORT"] != strconv.Itoa(p.Guest) {
			t.Fatal("port, environment or autostart mismatch")
		}
	}
	if db.Env["DVE_PHOTO_DB"] != "yes" || db.Ports[0].Guest == cache.Ports[0].Guest || photo.Env["DVE_REDIS_PORT"] != cache.Env["DVE_HTTP_PORT"] || photo.Env["DVE_PG_PORT"] != db.Env["DVE_HTTP_PORT"] {
		t.Fatal("incorrect database wiring")
	}
	x, y := db.Env["DVE_INITIAL_PASSWORD"], cache.Env["DVE_INITIAL_PASSWORD"]
	if x == y || len(x) < 16 || len(y) < 16 || x != photo.Env["DVE_INITIAL_PASSWORD"] || y != photo.Env["DVE_REDIS_PASSWORD"] {
		t.Fatal("incorrect credentials")
	}
	if _, e = PlanPhotoStack(req, nil, 3000); e == nil {
		t.Fatal("combined disk check missing")
	}
	req.RootfsSource = "untrusted"
	if _, e = PlanPhotoStack(req, nil, 8192); e == nil {
		t.Fatal("custom image accepted")
	}
}

func TestPhotoStackRollback(t *testing.T) {
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	spec := protocol.InstanceSpec{Name: "database", Appliance: "redis", ID: "vm-dependency"}
	first, e := a.Create(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.Delete(ctx, first.ID); e != nil {
		t.Fatal(e)
	}
	second, e := a.Create(ctx, spec)
	if e != nil {
		t.Fatal(e)
	}
	if a.RollbackPhotoDependency(ctx, first) == nil || len(a.List()) != 1 {
		t.Fatal("replacement removed")
	}
	if e = a.RollbackPhotoDependency(ctx, second); e != nil || len(a.List()) != 0 {
		t.Fatal("rollback failed", e)
	}
}

func TestPhotoStackHostCapacity(t *testing.T) {
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if err != nil {
		t.Fatal(err)
	}
	metrics := CollectHostMetrics(a.cfg.DataDir)
	if metrics.RAMTotalMB == 0 {
		t.Skip("requires RAM telemetry")
	}
	app := protocol.ServicePackages["immich"].Manifest()
	req := protocol.InstanceSpec{ID: "test", Name: "Photos", Appliance: "immich", Adapter: app.Runtime.Adapter, Arch: app.Runtime.Arch, Command: app.Start.Command, RootfsSource: app.Image.URL, RootfsSHA256: app.Image.SHA256, Ports: app.Ports, MemoryTargetMiB: metrics.RAMTotalMB}
	if _, err = a.PhotoPlan(req); err == nil || !strings.Contains(err.Error(), "exceed available RAM") {
		t.Fatal("expected capacity rejection", err)
	}
	if len(a.List()) != 0 {
		t.Fatal("unexpected guest created")
	}
	t.Log("Host RAM telemetry rejected oversized stack before provisioning")
}
