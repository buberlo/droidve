package serverbackup

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestGuestInventory(t *testing.T) {
	spec := protocol.InstanceSpec{ID: "vm-media", Appliance: "immich", PostgresID: "vm-db", RedisID: "vm-cache", RootfsSHA256: protocol.ServicePackages["immich"].SHA256, Env: map[string]string{"TOKEN": "private-example"}, RootfsSource: "https://private-example", Command: []string{"private-example"}}
	raw, _ := json.Marshal(spec)
	record := describeGuest(raw, spec)
	if record.PostgresID != "vm-db" || record.RedisID != "vm-cache" || record.CatalogueVersion == "" {
		t.Fatal("missing dependencies or version", record)
	}
	inv := Inventory{Guests: map[string]GuestRecord{"vm-media": record}}
	b, _ := json.Marshal(inv)
	if strings.Contains(string(b), "private-example") {
		t.Fatal("secret in inventory")
	}
	if inv.checkGuest(spec.ID, raw, spec) != nil || inv.checkGuest("vm-other", raw, spec) == nil || inv.checkGuest(spec.ID, append(raw, ' '), spec) == nil {
		t.Fatal("config binding")
	}
	if (Inventory{}).checkGuest(spec.ID, raw, spec) != nil {
		t.Fatal("legacy backup")
	}
	spec.RootfsSHA256 = strings.Repeat("a", 64)
	if describeGuest(raw, spec).CatalogueVersion != "" {
		t.Fatal("unverified version")
	}
	if guestDirectory("files/agent/instances/vm-media/rootfs/config.json") != "" {
		t.Fatal("nested configuration")
	}
}

func TestRestorePortIssues(t *testing.T) {
	guests := map[string]GuestRecord{"app": {Appliance: "immich", PostgresID: "db", RedisID: "cache"}, "db": {Appliance: "postgresql"}, "cache": {Appliance: "redis"}, "ui": {Appliance: "open-webui", ModelID: "model"}, "model": {Appliance: "llama-cpp"}}
	ports := map[string]guestPorts{"app": {pg: 5432, redis: 6379}, "db": {exposed: 5432}, "cache": {exposed: 6379}, "ui": {model: 8080}, "model": {exposed: 8080}}
	if checkPorts(guests, ports) != nil {
		t.Fatal("valid links flagged")
	}
	ports["db"] = guestPorts{exposed: 5433}
	ports["ui"] = savedPorts(protocol.InstanceSpec{Env: map[string]string{"DVE_MODEL_PORT": "private-example"}})
	ports["cache"] = savedPorts(protocol.InstanceSpec{Ports: []protocol.PortMapping{{Guest: 6379}, {Guest: 8000}}})
	b, _ := json.Marshal(checkPorts(guests, ports))
	if string(b) != `{"app":["PostgresID","RedisID"],"ui":["ModelID"]}` {
		t.Fatal(string(b))
	}
	if checkPorts(nil, ports) != nil {
		t.Fatal("legacy inventory")
	}
}
