package agent

import (
	"context"
	"errors"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/runtime"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupDependencies(t *testing.T) {
	var items []protocol.InstanceInfo
	for _, app := range []string{"immich", "open-webui", "redis", "postgresql", "llama-cpp", "manual"} {
		items = append(items, protocol.InstanceInfo{Appliance: app, Adapter: runtime.AdapterPocketLinux, AutoStart: app != "manual"})
	}
	order := startupOrder(items)
	if len(order) != 5 {
		t.Fatal("unexpected startup count")
	}
	for i, app := range []string{"redis", "postgresql", "llama-cpp", "immich", "open-webui"} {
		if order[i].Appliance != app {
			t.Fatal("wrong startup order")
		}
	}
	photo := items[0]
	photo.Env = map[string]string{}
	for _, key := range []string{"DVE_PG_PORT", "DVE_REDIS_PORT"} {
		server, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		_, port, _ := net.SplitHostPort(server.Addr().String())
		photo.Env[key] = port
	}
	if err := waitPhotoPorts(context.Background(), photo); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*50)
	defer cancel()
	photo.Env["DVE_REDIS_PORT"] = "0"
	if waitPhotoPorts(ctx, photo) == nil {
		t.Fatal("unavailable cache accepted")
	}
}

func TestNewPhotoDatabase(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	db := protocol.InstanceInfo{ID: "db", Appliance: "postgresql", RootfsPath: t.TempDir(), CreatedAt: time.Now(), Status: protocol.StateRunning, Ports: []protocol.PortMapping{{Guest: listener.Addr().(*net.TCPAddr).Port}}}
	current := db
	get := func(string) (protocol.InstanceInfo, bool) { return current, true }
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if !errors.Is(waitNewDatabase(ctx, db, get), context.DeadlineExceeded) {
		t.Fatal("temporary bootstrap listener accepted")
	}
	dir := filepath.Join(db.RootfsPath, "var/lib/postgresql")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, ".photo-db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = waitNewDatabase(t.Context(), db, get); err != nil {
		t.Fatal(err)
	}
	current.CreatedAt = db.CreatedAt.Add(time.Second)
	if waitNewDatabase(t.Context(), db, get) == nil {
		t.Fatal("replacement accepted")
	}
	current = db
	current.Status = protocol.StateFailed
	if waitNewDatabase(t.Context(), db, get) == nil {
		t.Fatal("failed service accepted")
	}
}
