package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

// Check only catalogue services on the worker's loopback interface. Do not
// follow redirects or send credentials, even when a service asks for them.
func probeServices(instances []protocol.InstanceInfo) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, 6)
	for i := range instances {
		g := &instances[i]
		if g.Status != protocol.StateRunning || len(g.Ports) == 0 {
			continue
		}
		if _, ok := protocol.ServicePackages[g.Appliance]; !ok && g.Appliance != "gitea" && g.Appliance != "llama-cpp" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			p := g.Ports[0]
			addr := fmt.Sprintf("127.0.0.1:%d", p.Guest)
			check := &protocol.ServiceCheck{Summary: "No response"}
			defer func() { check.Time = time.Now().UTC(); g.ServiceCheck = check }()
			if p.Protocol == "tcp" {
				c, e := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
				if e == nil {
					c.Close()
					check.Responding = true
					check.Summary = "TCP listening"
				}
				return
			}
			route := "/"
			switch g.Appliance {
			case "immich":
				route = "/api/server/ping"
			case "gitea":
				route = "/api/healthz"
			case "llama-cpp":
				route = "/health"
			case "pihole":
				route = "/admin/"
			}
			r, e := http.NewRequestWithContext(ctx, "GET", "http://"+addr+route, nil)
			if e != nil {
				return
			}
			tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
			res, e := tr.RoundTrip(r)
			if e != nil {
				return
			}
			defer res.Body.Close()
			check.Summary = fmt.Sprintf("HTTP %d", res.StatusCode)
			if g.Appliance == "immich" || g.Appliance == "gitea" {
				if res.StatusCode != http.StatusOK {
					return
				}
				// A web login page or another service on a reused port is not a health report.
				const limit = 64 << 10
				body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
				var report struct {
					Status string `json:"status"`
					Res    string `json:"res"`
				}
				if err != nil || len(body) > limit || json.Unmarshal(body, &report) != nil {
					check.Summary = "Invalid health response"
					return
				}
				if g.Appliance == "immich" {
					check.Responding = report.Res == "pong"
					check.Summary = "Immich API responding"
				} else {
					check.Responding = report.Status == "pass"
					check.Summary = "Gitea health check passed"
				}
				if !check.Responding {
					check.Summary = "Health check failed"
				}
				return
			}
			check.Responding = res.StatusCode < 400 || res.StatusCode == 401 || res.StatusCode == 403
		}()
	}
	wg.Wait()
}
