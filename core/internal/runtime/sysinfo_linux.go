//go:build linux

package runtime

import (
	"bufio"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
)

// CollectHostMetrics gathers Linux and Android telemetry (RAM, disk, battery, temp, Android version).
func CollectHostMetrics(dataDir string) protocol.HostMetrics {
	hn, _ := os.Hostname()
	ramTotal, ramUsed := readMemInfoMB()
	diskTotal, diskFree := readDiskMB(dataDir)
	battPct, charging := readBattery()
	tempC := readTempC()
	androidVer := readAndroidVersion()

	return protocol.HostMetrics{
		Hostname:       hn,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		AndroidVersion: androidVer,
		AndroidModel:   androidModel(),
		PageSize:       os.Getpagesize(),
		LANIP:          detectLANIP(),
		RAMTotalMB:     ramTotal,
		RAMUsedMB:      ramUsed,
		DiskTotalMB:    diskTotal,
		DiskFreeMB:     diskFree,
		BatteryPct:     battPct,
		Charging:       charging,
		TempC:          tempC,
		Timestamp:      time.Now().UTC(),
	}
}

// ProcessRAMMiB returns the resident memory (VmRSS) of a process in MiB.
func ProcessRAMMiB(pid int) int {
	if pid <= 0 {
		return 0
	}
	f, err := os.Open("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.Atoi(fields[1])
				if err == nil {
					if kb > 0 && kb < 1024 {
						return 1
					}
					return kb / 1024
				}
			}
		}
	}
	return 0
}

func readMemInfoMB() (totalMB, usedMB int) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var totalKB, availKB, freeKB int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		v, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB = v
		case "MemAvailable:":
			availKB = v
		case "MemFree:":
			freeKB = v
		}
	}
	if availKB == 0 {
		availKB = freeKB
	}
	usedKB := totalKB - availKB
	if usedKB < 0 {
		usedKB = 0
	}
	return int(totalKB / 1024), int(usedKB / 1024)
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

func readBattery() (pct int, charging bool) {
	pct = -1
	candidates := []string{
		"/sys/class/power_supply/battery",
		"/sys/class/power_supply/BAT0",
		"/sys/class/power_supply/BAT1",
	}
	for _, base := range candidates {
		capRaw, err := os.ReadFile(base + "/capacity")
		if err != nil {
			continue
		}
		if v, err := strconv.Atoi(strings.TrimSpace(string(capRaw))); err == nil {
			pct = v
			if stRaw, err := os.ReadFile(base + "/status"); err == nil {
				st := strings.ToLower(strings.TrimSpace(string(stRaw)))
				charging = st == "charging" || st == "full"
			}
			return pct, charging
		}
	}
	return pct, false
}

func readTempC() float64 {
	// Android battery temp is in tenths of degree C
	if raw, err := os.ReadFile("/sys/class/power_supply/battery/temp"); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && v > 0 {
			if v > 200 {
				return v / 10.0
			}
			return v
		}
	}
	if raw, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && v > 0 {
			if v > 1000 {
				return v / 1000.0
			}
			return v
		}
	}
	return 0
}

// detectLANIP returns the host's non-loopback IPv4 address while guarding against
// Android 11+ SELinux netlink EACCES/EPERM errors from net.Interfaces().
func detectLANIP() string {
	if ip := crypto.PreferredLANIP(); ip != "" && ip != "127.0.0.1" {
		return ip
	}
	for _, target := range []string{"192.168.1.1:80", "10.0.0.1:80", "8.8.8.8:80"} {
		conn, err := net.DialTimeout("udp4", target, 200*time.Millisecond)
		if err != nil {
			continue
		}
		addr, ok := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()
		if ok && addr != nil && addr.IP != nil {
			if v4 := addr.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsUnspecified() {
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}

// Device model is constant across heartbeats and independent of the display name.
var androidModel = sync.OnceValue(func() string {
	if runtime.GOOS != "android" {
		return ""
	}
	out, err := exec.Command("/system/bin/getprop", "ro.product.model").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
})

func readAndroidVersion() string {
	if raw, err := os.ReadFile("/system/build.prop"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "ro.build.version.release=") {
				if v := strings.TrimSpace(strings.TrimPrefix(line, "ro.build.version.release=")); v != "" {
					return v
				}
			}
		}
	}
	if runtime.GOOS == "android" {
		if out, err := exec.Command("getprop", "ro.build.version.release").Output(); err == nil {
			if v := strings.TrimSpace(string(out)); v != "" {
				return v
			}
		}
	} else if _, err := os.Stat("/system/build.prop"); err == nil {
		if out, err := exec.Command("getprop", "ro.build.version.release").Output(); err == nil {
			if v := strings.TrimSpace(string(out)); v != "" {
				return v
			}
		}
	}
	return ""
}
