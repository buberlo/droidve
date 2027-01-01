package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

// Opt in with the isolated --photos rehearsal's guest directory. Never
// accept a user-supplied URL, forward credentials, or change guest state.
func TestLiveImmichHealth(t *testing.T) {
	dir := os.Getenv("DVE_PHOTO_TEST_GUEST")
	if dir == "" {
		t.Skip("requires a running --photos rehearsal")
	}
	config := filepath.Join(dir, "config.json")
	deadline := time.Now().Add(55 * time.Minute)
	var spec protocol.InstanceSpec
	for {
		if _, err := os.Stat(dir); err != nil {
			t.Fatal("rehearsal guest unavailable")
		}
		raw, err := os.ReadFile(config)
		if err == nil && json.Unmarshal(raw, &spec) == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("installation timed out")
		}
		time.Sleep(time.Second)
	}
	if spec.ID != filepath.Base(dir) || spec.Appliance != "immich" || spec.PostgresID == "" || spec.RedisID == "" || len(spec.Ports) != 1 || spec.Ports[0].Guest != 13230 || spec.Ports[0].LAN != 0 {
		t.Fatal("expected the default isolated photo stack")
	}
	t.Log("Dedicated databases linked. Checking local Immich API.")
	guests := []protocol.InstanceInfo{{Appliance: spec.Appliance, Status: protocol.StateRunning, Ports: spec.Ports}}
	for end := time.Now().Add(3 * time.Minute); time.Now().Before(end); {
		if _, err := os.Stat(config); err != nil {
			t.Fatal("rehearsal ended before health check passed")
		}
		probeServices(guests)
		c := guests[0].ServiceCheck
		if c != nil && c.Responding && c.Summary == "Immich API responding" && !c.Time.IsZero() {
			t.Log(c.Summary, c.Time)
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("Immich API did not respond")
}
