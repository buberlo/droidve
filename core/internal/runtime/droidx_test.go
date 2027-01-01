package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/klauspost/compress/zstd"
)

func TestDroidXDisk(t *testing.T) {
	var buf bytes.Buffer
	enc, _ := zstd.NewWriter(&buf)
	enc.Write([]byte("fixture"))
	enc.Close()
	dir := t.TempDir()
	unpack := func(n int64) error {
		return unpackDroidX(context.Background(), bytes.NewReader(buf.Bytes()), dir, n, 1024)
	}
	if unpack(6) == nil || unpack(8) == nil {
		t.Fatal("size mismatch accepted")
	}
	if e := unpack(7); e != nil {
		t.Fatal(e)
	}
	if unpack(7) == nil {
		t.Fatal("replaced existing disk")
	}
	files, _ := os.ReadDir(dir)
	data, e := os.ReadFile(filepath.Join(dir, "arch.img"))
	if e != nil || len(files) != 1 || len(data) != 1024 || string(data[:7]) != "fixture" {
		t.Fatal("wrong disk")
	}
}

// Run only in the isolated Android instrumentation profile with a disposable disk.
func TestDroidXAndroid(t *testing.T) {
	lib := os.Getenv("DVE_UML_TEST_LIB")
	if lib == "" {
		t.Skip("requires ARM64 Android instrumentation")
	}
	ctx := context.Background()
	base := os.Getenv("DVE_UML_TEST_HOME")
	if !strings.HasSuffix(base, "/de.droidve.umllab/files") {
		t.Fatal("requires isolated test profile")
	}
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: filepath.Join(base, "agent"), RuntimeBin: filepath.Join(lib, "libdroidve_runtime.so"), ImageFetcher: func(context.Context, string, string, string) (string, error) {
		return filepath.Join(base, "arch.img.zst"), nil
	}})
	if e != nil {
		t.Fatal(e)
	}
	m := protocol.DroidX()
	var g protocol.InstanceInfo
	list := a.List()
	first := len(list) == 0
	if len(list) == 0 {
		g, e = a.Create(ctx, protocol.InstanceSpec{Name: "arch", Appliance: "droidx", Adapter: AdapterPocketLinux, RootfsSource: m.Image.URL, RootfsSHA256: m.Image.SHA256, Arch: "arm64", MemoryTargetMiB: 1024, Command: m.Start.Command})
		if e != nil {
			t.Fatal(e)
		}
		t.Log("verified Arch disk installed")
	} else {
		g = list[0]
		// A console normally replays the last session. Ignore that transcript here.
		mi, _ := a.getManaged(g.ID)
		mi.mu.Lock()
		mi.ring = NewRingBuffer(64 << 10)
		mi.mu.Unlock()
	}
	if _, e = a.Start(ctx, g.ID); e != nil {
		t.Fatal(e)
	}
	c, e := a.OpenConsole(ctx, g.ID, "lab", 110, 35)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	defer func() {
		if _, e := a.Stop(ctx, g.ID); e != nil {
			t.Error(e)
		}
	}()
	deadline := time.After(100 * time.Second)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var out strings.Builder
	sent := false
	for {
		select {
		case <-deadline:
			t.Fatal("boot timeout")
		case <-tick.C:
			state, _ := a.Get(g.ID)
			if state.Status != protocol.StateRunning {
				t.Fatal("kernel exited", state.LastError)
			}
		case b, ok := <-c.Output():
			if !ok {
				t.Fatal("console closed")
			}
			os.Stdout.Write(b)
			out.Write(b)
			if !sent && strings.Contains(out.String(), "login:") {
				sent = true
				c.Write([]byte("root\r"))
				time.Sleep(time.Second)
				probe := "test -f /var/lib/dve-uml-probe"
				if first {
					probe = "touch /var/lib/dve-uml-probe && sync"
				}
				c.Write([]byte("uname -a; cat /etc/os-release | head -3; findmnt -n -o FSTYPE /; " + probe + " && printf 'DVE_%s\\n' ARCH_OK\r"))
			}
			if strings.Contains(out.String(), "DVE_ARCH_OK") {
				t.Log("interactive shell verified")
				return
			}
		}
	}
}

func TestDroidXUnpackCanceled(t *testing.T) {
	var buf bytes.Buffer
	enc, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	enc.Write([]byte("fixture"))
	enc.Close()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := unpackDroidX(ctx, &buf, dir, 7, 1024); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal("canceled install left an incomplete disk")
	}
}

func TestDroidXCatalog(t *testing.T) {
	count := 0
	for _, m := range protocol.BuiltinAppliances() {
		if m.Metadata.Name != "droidx" {
			continue
		}
		count++
		if m.Runtime.Adapter != AdapterPocketLinux || m.Runtime.Arch != "arm64" || m.Runtime.Base != "uml-arm64" || len(m.Ports) != 0 || m.Image.SHA256 != protocol.DroidXSHA || m.Image.URL != protocol.DroidXImage || len(m.Start.Command) != 1 || m.Start.Command[0] != "droidx-uml" {
			t.Fatal("unexpected DroidX defaults")
		}
	}
	if count != 1 {
		t.Fatalf("got %d DroidX entries", count)
	}
}
