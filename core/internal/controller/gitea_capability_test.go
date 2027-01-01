package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/store"
)

func TestGiteaOwnerCapabilityPerConnection(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub(st)
	beat := func(ac *AgentConn, caps ...string) {
		b, err := json.Marshal(protocol.HostMetrics{Capabilities: caps})
		if err != nil {
			t.Fatal(err)
		}
		h.handleAgentEvent(ac, protocol.RPCMessage{Method: "heartbeat", Params: b})
	}
	old := newAgentConn("worker", nil)
	h.agents["worker"] = old
	beat(old, protocol.CapGiteaOwner)
	if !old.giteaOwner.Load() {
		t.Fatal("supported worker missed")
	}
	fresh := newAgentConn("worker", nil)
	h.agents["worker"] = fresh
	// A delayed heartbeat must not authorize the replacement connection.
	beat(old, protocol.CapGiteaOwner)
	refuse := func() {
		t.Helper()
		err := h.Call(context.Background(), "worker", "create_instance", protocol.InstanceSpec{Appliance: "gitea", Env: map[string]string{"DVE_INITIAL_PASSWORD": "fixture password"}}, nil)
		if err == nil || !strings.Contains(err.Error(), "Update this worker") || len(fresh.pending) != 0 {
			t.Fatal("unexpected dispatch", err)
		}
	}
	refuse()
	beat(fresh, protocol.CapGiteaOwner)
	if !fresh.giteaOwner.Load() {
		t.Fatal("replacement capability missing")
	}
	beat(fresh, protocol.CapPortMapping)
	refuse()
}
