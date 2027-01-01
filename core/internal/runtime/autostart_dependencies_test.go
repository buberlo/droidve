package runtime

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestColdStartDependencies(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	model := protocol.InstanceSpec{ID: "model", Name: "Local model", Appliance: "llama-cpp", Ports: []protocol.PortMapping{{Guest: port}}}
	app := protocol.InstanceSpec{ID: "ui", Appliance: "open-webui", ModelID: "model", AutoStart: true, Env: map[string]string{"DVE_MODEL_PORT": strconv.Itoa(port)}}
	a := &PocketLinuxAdapter{instances: map[string]*managedInstance{
		"model": {spec: model, status: protocol.StateStopped},
		"ui":    {spec: app, status: protocol.StateStopped},
	}}
	check := func(expected string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		info, err := a.Autostart(ctx, "ui")
		current, ok := a.Get("ui")
		if err == nil || !ok || current.Status != protocol.StateStopped || current.LastError != info.LastError || !strings.Contains(current.LastError, expected) {
			t.Fatal("missing startup diagnostic", err, current.LastError)
		}
		t.Log("Cold start", expected, "reported to inventory")
	}
	check("start Local model")
	if a.instances["model"].status != protocol.StateStopped {
		t.Fatal("disabled dependency enabled")
	}
	a.instances["model"].status = protocol.StateRunning
	if err = WaitServicePorts(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	t.Log("Cold start local model listener ready")
	listener.Close()
	check("llama.cpp is unavailable")
	a.instances["ui"].spec.Env["DVE_MODEL_PORT"] = "0"
	check("instance or port changed")
	a.instances["ui"].spec.AutoStart = false
	if _, err = a.Autostart(t.Context(), "ui"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatal("disabled guest started")
	}
	t.Log("Cold start disabled guest preserved")
	photo := protocol.InstanceSpec{ID: "ui", Appliance: "immich", AutoStart: true, Env: map[string]string{"DVE_PG_PORT": strconv.Itoa(port)}}
	a.instances["ui"].spec = photo
	check("PostgreSQL is unavailable")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = WaitServicePorts(ctx, photo); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored", err)
	}
	photo.Env["DVE_PG_PORT"] = "invalid-secret"
	if err = WaitServicePorts(t.Context(), photo); err == nil || strings.Contains(err.Error(), "invalid-secret") {
		t.Fatal("invalid port handling")
	}
	t.Log("Cold start cancellation and invalid port redaction passed")
}
