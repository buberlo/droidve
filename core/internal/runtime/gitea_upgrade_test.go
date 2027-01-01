package runtime

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

// Run only through scripts/check_gitea_upgrade.py with a fresh local fixture.
func TestGiteaBinaryRecovery(t *testing.T) {
	dir := os.Getenv("DVE_GITEA_LAB")
	if dir == "" {
		t.Skip("no disposable ARM64 appliance")
	}
	if !filepath.IsAbs(dir) || dir != os.Getenv("TMPDIR") {
		t.Fatal("invalid fixture")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	port := func() int {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		check(e)
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	input := bufio.NewScanner(os.Stdin)
	next := func() string {
		t.Helper()
		if !input.Scan() {
			t.Fatal("test driver stopped")
		}
		return input.Text()
	}
	password := next()
	if len(password) < 24 {
		t.Fatal("missing temporary login")
	}
	work := t.TempDir()
	a, e := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: work, RuntimeBin: filepath.Join(dir, "droidve-runtime"), ExtractBin: filepath.Join(dir, "droidve-extract")})
	check(e)
	defer a.StopAll(ctx)
	fake := false
	p := port()
	g, e := a.Create(ctx, protocol.InstanceSpec{Name: "upgrade-lab", Appliance: "gitea", Fakeroot: &fake, Command: []string{"/opt/gitea/start-gitea.sh"}, RootfsSource: filepath.Join(dir, "base.tar.gz"), Env: map[string]string{"GITEA_HTTP_PORT": strconv.Itoa(p), "DVE_INITIAL_PASSWORD": password}, Ports: []protocol.PortMapping{{Name: "http", Guest: p}}})
	check(e)
	run := func(guest protocol.InstanceInfo, stage string) {
		t.Helper()
		_, e := a.Start(ctx, guest.ID)
		check(e)
		fmt.Printf("READY %s %d\n", stage, guest.Ports[0].Guest)
		if next() != "verified" {
			t.Fatal("service checks failed")
		}
		_, e = a.Stop(ctx, guest.ID)
		check(e)
		db := filepath.Join(guest.RootfsPath, "var/lib/gitea/data/gitea.db")
		fmt.Printf("DATABASE %s\n", db)
		if next() != "integrity" {
			t.Fatal("database check failed")
		}
	}
	run(g, "baseline")
	a.scanUpdates(ctx, g.ID)
	if got := a.List()[0].UpdateNotice; got != "Optional Gitea patch" && got != "Launcher update paused" {
		t.Fatal("missing scan notice", got)
	} else {
		t.Log("Passive discovery:", got)
	}
	patch := protocol.RecoveryRequest{Instance: g.ID, Action: "gitea-patch", Revision: giteaPair}
	a.fetchGitea = func(string, int64) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("corrupt"))}, nil
	}
	if _, err := a.Recovery(ctx, patch); err == nil || !strings.Contains(err.Error(), "configure incremental") {
		t.Fatal("missing repository not rejected", err)
	}
	pub, key, e := vault.Kit()
	check(e)
	req := protocol.RecoveryRequest{Instance: g.ID, Action: "init", Password: rand.Text(), Recipient: pub, Keep: 3}
	_, e = a.Recovery(ctx, req)
	check(e)
	if _, err := a.Recovery(ctx, patch); err == nil || !strings.Contains(err.Error(), "failed verification") {
		t.Fatal("damaged patch not rejected", err)
	}
	for _, bad := range []protocol.RecoveryRequest{{Instance: g.ID, Action: "gitea-patch", Revision: "stale"}, {Instance: g.ID, Action: "gitea-patch", Revision: giteaPair, Once: true}} {
		if _, err := a.Recovery(ctx, bad); err == nil {
			t.Fatal("unsafe approval accepted")
		}
	}
	t.Log("Missing backup, corrupt file, stale revision and approval bypass rejected")
	fmt.Println("CANDIDATE")
	source := next()
	if source != "staged" && source != "download" && source != "resume" && source != "device-cache" {
		t.Fatal("missing candidate")
	}
	partial, e := patchCache(work)
	check(e)
	check(partial.Truncate(0))
	if source == "device-cache" {
		f, err := os.Open(filepath.Join(dir, "prefix"))
		check(err)
		size, err := io.Copy(partial, io.LimitReader(f, giteaBytes))
		check(f.Close())
		check(err)
		if size <= 0 || size >= giteaBytes {
			t.Fatal("invalid device cache size")
		}
		t.Log("Reusing on-device HTTPS prefix", size)
	}
	check(partial.Close())
	if source == "resume" {
		f, e := os.Open(filepath.Join(dir, "candidate"))
		check(e)
		a.fetchGitea = func(url string, offset int64) (*http.Response, error) {
			if offset != 0 {
				return nil, fmt.Errorf("simulated disconnect")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(io.LimitReader(f, giteaBytes-(2<<20)))}, nil
		}
		_, e = a.Recovery(ctx, patch)
		check(f.Close())
		if e == nil || !strings.Contains(e.Error(), "simulated disconnect") {
			t.Fatal("interruption not reported", e)
		}
		before, e := vault.Open(filepath.Join(work, "recovery", g.ID))
		check(e)
		if len(before.Points) != 0 {
			t.Fatal("interrupted transfer created a recovery point")
		}
		t.Log("Simulated interruption before backup PASS")
	}
	other, e := a.Create(ctx, protocol.InstanceSpec{Name: "backup-lab", Command: []string{"/bin/sh"}})
	check(e)
	independent := protocol.RecoveryRequest{Instance: other.ID, Action: "init", Password: rand.Text(), Recipient: pub, Keep: 2}
	_, e = a.Recovery(ctx, independent)
	check(e)
	a.fetchGitea = func(url string, offset int64) (*http.Response, error) {
		if _, e := a.Start(ctx, g.ID); e == nil {
			t.Fatal("guest started during patch")
		}
		independent.Action = "capture"
		_, e := a.Recovery(ctx, independent)
		check(e)
		saved, e := vault.Open(filepath.Join(work, "recovery", other.ID))
		check(e)
		if len(saved.Points) == 0 {
			t.Fatal("missing independent backup")
		}
		independent.Action = "verify"
		independent.At = saved.Points[0].At.Format(time.RFC3339Nano)
		independent.Kit = true
		independent.Password = key
		_, e = a.Recovery(ctx, independent)
		check(e)
		for _, req := range []protocol.RecoveryRequest{{Instance: g.ID, Action: "settings"}, {Instance: other.ID, Action: "gitea-patch"}} {
			if _, err := a.Recovery(ctx, req); err == nil || err.Error() != "Gitea patch in progress" {
				t.Fatal("missing patch reservation", err)
			}
		}
		if _, err := a.RestoreSnapshot(ctx, g.ID, "snapshot"); err == nil || err.Error() != "Gitea patch in progress" {
			t.Fatal("snapshot reservation", err)
		}
		t.Log("Second guest backup and trial restore passed and patch reservations enforced")
		if source == "resume" {
			if offset < giteaBytes-(2<<20) {
				t.Fatal("lost partial prefix")
			}
			response, err := giteaReader(ctx)(url, offset)
			if err == nil {
				if response.StatusCode != 206 {
					response.Body.Close()
					t.Fatal("range not honored")
				}
				t.Log("HTTPS range resumed after", offset, "bytes")
			}
			return response, err
		}
		f, e := os.Open(filepath.Join(dir, "candidate"))
		return &http.Response{StatusCode: 200, Body: f}, e
	}
	if source == "device-cache" || source == "download" {
		// Use the unmodified production transport and its transfer deadline.
		a.fetchGitea = nil
	}
	send := func(status any) {
		data, e := json.Marshal(status)
		check(e)
		fmt.Println("MAINTENANCE", string(data))
	}
	info, e := a.Recovery(ctx, protocol.RecoveryRequest{Action: "check", Instance: g.ID})
	check(e)
	send(info)
	var request protocol.RecoveryRequest
	check(json.Unmarshal([]byte(next()), &request))
	request.Instance = g.ID
	if request.Action != "gitea-patch" || request.Revision != giteaPair {
		t.Fatal("unexpected dashboard request")
	}
	done := make(chan struct{})
	monitor := make(chan struct{})
	go func() {
		defer close(monitor)
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		var last protocol.PatchProgress
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				info, ok := a.Get(g.ID)
				if !ok || info.Patch == nil {
					continue
				}
				current := *info.Patch
				if current.Phase == last.Phase && current.Received-last.Received < 4<<20 {
					continue
				}
				data, _ := json.Marshal(current)
				fmt.Println("PATCHPROGRESS", string(data))
				last = current
			}
		}
	}()
	updated, e := a.Recovery(ctx, request)
	close(done)
	<-monitor
	check(e)
	if final, ok := a.Get(g.ID); !ok || final.Patch != nil {
		t.Fatal("stale update progress")
	}
	send(updated)
	if next() != "confirmed" {
		t.Fatal("missing dashboard confirmation")
	}
	repo, e := vault.Open(filepath.Join(work, "recovery", g.ID))
	check(e)
	if len(repo.Points) != 1 {
		t.Fatal("missing recovery point")
	}
	check(repo.Audit(ctx))
	req.At = repo.Points[0].At.Format(time.RFC3339Nano)
	after, e := a.Recovery(ctx, protocol.RecoveryRequest{Action: "check", Instance: g.ID})
	check(e)
	status := after.(updateStatus).Binary
	if status == nil || status.Installed != "1.23.8" || status.RestoreAt != req.At {
		t.Fatal("lost rollback shortcut")
	}
	if _, err := a.Recovery(ctx, patch); err == nil {
		t.Fatal("replayed binary patch")
	}
	t.Log("Encrypted pre-update point audited")
	run(g, "updated")
	run(g, "restarted")
	req.Action = "restore"
	req.Password = key
	req.Kit = true
	req.Name = "rollback-lab"
	req.Port = port()
	for req.Port == p {
		req.Port = port()
	}
	v, e := a.Recovery(ctx, req)
	check(e)
	copy := v.(protocol.InstanceInfo)
	if copy.ID == g.ID || copy.AutoStart || copy.AutoUpdate || copy.Status != protocol.StateStopped {
		t.Fatal("copy not isolated")
	}
	run(copy, "restored")
	run(g, "preserved")
}
