package runtime

import (
	"encoding/binary"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

// Account for visible descendants as well as the launcher. Android may hide
// unrelated processes. Never report a missing sample as an idle guest.
type procTime struct {
	parent       int
	start, ticks uint64
}
type cpuSampler struct {
	sync.Mutex
	at       time.Time
	previous map[int]procTime
	values   map[int]float64
}

func clockTicks() uint64 {
	data, _ := os.ReadFile("/proc/self/auxv")
	width := strconv.IntSize / 8
	word := func(b []byte) uint64 {
		if width == 4 {
			return uint64(binary.NativeEndian.Uint32(b))
		}
		return binary.NativeEndian.Uint64(b)
	}
	for len(data) >= 2*width {
		if word(data) == 17 {
			return word(data[width:])
		} // AT_CLKTCK
		data = data[2*width:]
	}
	return 0
}

func processTimes() map[int]procTime {
	entries, _ := os.ReadDir("/proc")
	out := make(map[int]procTime)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		b, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		line := string(b)
		end := strings.LastIndexByte(line, ')')
		if end < 0 {
			continue
		}
		f := strings.Fields(line[end+1:])
		if len(f) < 20 {
			continue
		}
		parent, e1 := strconv.Atoi(f[1])
		user, e2 := strconv.ParseUint(f[11], 10, 64)
		sys, e3 := strconv.ParseUint(f[12], 10, 64)
		start, e4 := strconv.ParseUint(f[19], 10, 64)
		if e1 == nil && e2 == nil && e3 == nil && e4 == nil {
			out[pid] = procTime{parent, start, user + sys}
		}
	}
	return out
}

func treeCPU(pid int, old, cur map[int]procTime, seconds float64, hz uint64) (float64, bool) {
	root, ok := cur[pid]
	prior, seen := old[pid]
	if !ok || !seen || root.start != prior.start || seconds <= 0 || hz == 0 {
		return 0, false
	}
	var ticks uint64
	for id, p := range cur {
		before, exists := old[id]
		if !exists || before.start != p.start || before.ticks > p.ticks {
			continue
		}
		for n := 0; id > 0 && n < len(cur); n++ {
			if id == pid {
				ticks += p.ticks - before.ticks
				break
			}
			id = cur[id].parent
		}
	}
	return 100 * float64(ticks) / float64(hz) / seconds, true
}

func (s *cpuSampler) measure(list []protocol.InstanceInfo) {
	s.Lock()
	defer s.Unlock()
	now := time.Now()
	if now.Sub(s.at) >= time.Second {
		s.values = make(map[int]float64)
		var cur map[int]procTime
		var hz uint64
		for _, g := range list {
			if g.Status != protocol.StateRunning || g.PID <= 0 {
				continue
			}
			if cur == nil {
				hz = clockTicks()
				cur = processTimes()
			}
			if v, ok := treeCPU(g.PID, s.previous, cur, now.Sub(s.at).Seconds(), hz); ok {
				s.values[g.PID] = v
			}
		}
		s.at, s.previous = now, cur
	}
	for i, g := range list {
		if v, ok := s.values[g.PID]; ok && g.Status == protocol.StateRunning {
			list[i].CPUPercent = &v
		}
	}
}
