package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

func TestImmichRecoveryDependencies(t *testing.T) {
	a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	create := func(app string, port int) protocol.InstanceInfo {
		t.Helper()
		g, e := a.Create(ctx, protocol.InstanceSpec{Name: app, Appliance: app, Command: []string{"/bin/sh"}, Ports: []protocol.PortMapping{{Name: app, Guest: port}}, Env: map[string]string{"DVE_PG_PORT": "13050", "DVE_REDIS_PORT": "13051"}})
		if e != nil {
			t.Fatal(e)
		}
		return g
	}
	source := create("immich", 13052)
	pg := create("postgresql", 14050)
	redis := create("redis", 14051)
	file := "sample.jpg"
	if err = os.WriteFile(filepath.Join(source.RootfsPath, file), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	p := protocol.RecoveryRequest{Instance: source.ID, Name: "restored-photos", Action: "init", Recipient: pub, Password: "local fixture passphrase", Keep: 2, Port: 14052}
	if _, err = a.Recovery(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Action = "capture"
	if _, err = a.Recovery(ctx, p); err != nil {
		t.Fatal(err)
	}
	repo, err := vault.Open(filepath.Join(a.cfg.DataDir, "recovery", source.ID))
	if err != nil {
		t.Fatal(err)
	}
	p.At = repo.Points[0].At.Format(time.RFC3339Nano)
	p.Action = "restore"
	p.Password = secret
	p.Kit = true
	for _, ids := range [][2]string{{"", ""}, {redis.ID, pg.ID}, {pg.ID, "unknown"}, {pg.ID, ""}} {
		p.PostgresID, p.RedisID = ids[0], ids[1]
		if _, err = a.Recovery(ctx, p); err == nil || len(a.List()) != 3 {
			t.Fatal("invalid selection published a guest")
		}
	}
	t.Log("Missing, swapped and unknown dependencies rejected")
	p.PostgresID, p.RedisID = pg.ID, redis.ID
	data, err := a.Recovery(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	copy := data.(protocol.InstanceInfo)
	if copy.PostgresID != pg.ID || copy.RedisID != redis.ID {
		t.Fatal("missing database links in inventory")
	}
	if copy.Env["DVE_PG_PORT"] != "14050" || copy.Env["DVE_REDIS_PORT"] != "14051" || copy.Env["DVE_HTTP_PORT"] != "14052" || copy.Status != protocol.StateStopped {
		t.Fatal("wrong restored endpoints")
	}
	if b, e := os.ReadFile(filepath.Join(copy.RootfsPath, file)); e != nil || string(b) != "fixture" {
		t.Fatal("missing test file")
	}
	original, _ := a.getManaged(source.ID)
	if original.spec.Env["DVE_PG_PORT"] != "13050" || original.spec.Env["DVE_REDIS_PORT"] != "13051" {
		t.Fatal("source config modified")
	}
	if _, err = a.Start(ctx, copy.ID); err == nil {
		t.Fatal("started before dependencies")
	}
	restored, _ := a.getManaged(copy.ID)
	db, _ := a.getManaged(pg.ID)
	cache, _ := a.getManaged(redis.ID)
	db.status, cache.status = protocol.StateRunning, protocol.StateRunning
	if err = a.checkServiceDependencies(restored.spec); err != nil {
		t.Fatal(err)
	}
	restored.status = protocol.StateCreating
	if _, e := a.Start(ctx, copy.ID); e == nil {
		t.Fatal("started incomplete installation")
	}
	for _, state := range []protocol.InstanceState{protocol.StateCreating, protocol.StateStarting, protocol.StateRunning, protocol.StateStopping} {
		restored.status = state
		for _, id := range []string{redis.ID, pg.ID} {
			if a.CheckServiceConsumers(id) == nil {
				t.Fatal("database change allowed during", state)
			}
		}
	}
	order := a.shutdownOrder()
	for _, id := range order {
		if id == copy.ID {
			break
		}
		if id == pg.ID || id == redis.ID {
			t.Fatal("database shutdown precedes client")
		}
	}
	t.Log("Dependency changes blocked during install and operation. Client shuts down first.")
	restored.status = protocol.StateRunning
	if err = a.Delete(ctx, pg.ID); err == nil {
		t.Fatal("deleted active dependency")
	}
	restored.status, db.status, cache.status = protocol.StateStopped, protocol.StateStopped, protocol.StateStopped
	if err = a.Delete(ctx, pg.ID); err != nil {
		t.Fatal(err)
	}
	replacement := create("postgresql", 14050)
	if replacement.ID == pg.ID {
		t.Fatal("fixture reused identifier")
	}
	if err = a.checkServiceDependencies(restored.spec); err == nil {
		t.Fatal("accepted reused port")
	}
	t.Log("Stopped dependencies, removal while in use and port reuse blocked")
	t.Log("Recovered media file and three remapped ports verified. Source unchanged.")
}
