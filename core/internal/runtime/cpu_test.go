package runtime

import (
	"github.com/buberlo/droidve/internal/protocol"
	"os"
	"testing"
	"time"
)

func TestTreeCPU(t *testing.T) {
	old := map[int]procTime{1: {0, 10, 5}, 2: {1, 20, 6}, 3: {2, 30, 7}, 4: {1, 40, 9}, 5: {0, 60, 1}}
	cur := map[int]procTime{1: {0, 10, 55}, 2: {1, 20, 56}, 3: {2, 30, 57}, 4: {1, 50, 500}, 5: {0, 60, 600}}
	if v, ok := treeCPU(1, old, cur, 1, 100); !ok || v != 150 {
		t.Fatal(v, ok)
	}
	if _, ok := treeCPU(4, old, cur, 1, 100); ok {
		t.Fatal("reused PID")
	}
}
func TestLiveCPU(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no procfs")
	}
	list := []protocol.InstanceInfo{{PID: os.Getpid(), Status: protocol.StateRunning}}
	var s cpuSampler
	s.measure(list)
	if list[0].CPUPercent != nil {
		t.Fatal("premature sample")
	}
	end := time.Now().Add(1100 * time.Millisecond)
	for time.Now().Before(end) {
	}
	s.measure(list)
	if list[0].CPUPercent == nil || *list[0].CPUPercent <= 0 {
		t.Fatal("missing busy sample")
	}
	t.Logf("Busy process %.1f%% of one core", *list[0].CPUPercent)
}
