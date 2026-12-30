//go:build !linux

package runtime

import (
	"os"
	"runtime"
	"syscall"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
)

// CollectHostMetrics gathers portable host telemetry on macOS / non-Linux systems.
func CollectHostMetrics(dataDir string) protocol.HostMetrics {
	hn, _ := os.Hostname()
	diskTotal, diskFree := readDiskMB(dataDir)

	return protocol.HostMetrics{
		Hostname:    hn,
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		PageSize:    os.Getpagesize(),
		LANIP:       crypto.PreferredLANIP(),
		RAMTotalMB:  0,
		RAMUsedMB:   0,
		DiskTotalMB: diskTotal,
		DiskFreeMB:  diskFree,
		BatteryPct:  -1,
		Charging:    false,
		TempC:       0,
		Timestamp:   time.Now().UTC(),
	}
}

// ProcessRAMMiB returns 0 on non-Linux hosts where /proc is absent.
func ProcessRAMMiB(pid int) int {
	return 0
}

func readDiskMB(path string) (totalMB, freeMB int) {
	if path == "" {
		path = "."
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	bsize := uint64(st.Bsize)
	total := (st.Blocks * bsize) / (1024 * 1024)
	free := (st.Bavail * bsize) / (1024 * 1024)
	return int(total), int(free)
}
