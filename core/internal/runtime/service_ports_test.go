package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
)

func TestHomeServiceRecoveryPorts(t *testing.T) {
	for _, app := range []string{"home-assistant", "pihole", "jellyfin"} {
		t.Run(app, func(t *testing.T) {
			ctx := context.Background()
			a, err := NewPocketLinuxAdapter(PocketLinuxConfig{DataDir: t.TempDir(), RuntimeBin: "/unused"})
			if err != nil {
				t.Fatal(err)
			}
			ports := []protocol.PortMapping{{Name: "http", Guest: 13453}}
			env := map[string]string{"DVE_HTTP_PORT": "13453"}
			if app == "pihole" {
				env["DVE_DNS_LAN"] = "16444"
				env["DVE_DNS_PORT"] = "15604"
				for _, proto := range []string{"udp", "tcp"} {
					ports = append(ports, protocol.PortMapping{Name: "dns", Protocol: proto, Guest: 15604, LAN: 16444})
				}
			}
			g, err := a.Create(ctx, protocol.InstanceSpec{Name: app, Appliance: app, Command: []string{"/bin/sh"}, Ports: ports, Env: env})
			if err != nil {
				t.Fatal(err)
			}
			file := "var/lib/home-assistant/configuration.yaml"
			configData := "frontend:\nhttp:\n  server_host: 127.0.0.1\n  server_port: 13453\ninput_boolean:\n  test:\n    name: My device 13453\n"
			write := func(data string) {
				f := filepath.Join(g.RootfsPath, file)
				if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(f, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			customError := "custom Home Assistant"
			if app == "jellyfin" {
				file = "var/lib/jellyfin/config/network.xml"
				configData = "<NetworkConfiguration><!-- preserved --><InternalHttpPort>13453</InternalHttpPort><LocalNetworkAddresses><string>127.0.0.1</string></LocalNetworkAddresses><Other>13453</Other></NetworkConfiguration>"
				customError = "custom Jellyfin"
			}
			if app != "pihole" {
				write(configData)
			}
			snap := func(label string) string {
				s, e := a.Snapshot(ctx, g.ID, label, "")
				if e != nil {
					t.Fatal(e)
				}
				mi, _ := a.getManaged(g.ID)
				return filepath.Join(mi.snapsDir, s.ID+".tar.gz")
			}
			archive := snap("original")
			req := protocol.BackupChunk{Name: "restored", Port: 14453}
			if app == "pihole" {
				for _, bad := range []int{16444 - 2151, 65000, 15604} {
					if _, err = a.restoreCopy(archive, protocol.BackupChunk{Name: "blocked", Port: bad}); err == nil {
						t.Fatalf("accepted conflicting or invalid port %d", bad)
					}
				}
			}
			c, err := a.restoreCopy(archive, req)
			if err != nil {
				t.Fatal(err)
			}
			if c.Env["DVE_HTTP_PORT"] != "14453" || c.Ports[0].Guest != 14453 {
				t.Fatal("HTTP port unchanged")
			}
			if app == "pihole" {
				if len(c.Ports) != 3 || c.Env["DVE_DNS_PORT"] != "16604" || c.Env["DVE_DNS_LAN"] != "" {
					t.Fatal("wrong DNS settings")
				}
				for i, proto := range []string{"udp", "tcp"} {
					p := c.Ports[1+i]
					if p.Protocol != proto || p.Guest != 16604 || p.LAN != 0 {
						t.Fatal(p)
					}
				}
				t.Log("UDP and TCP restored locally. LAN disabled. Conflicts rejected.")
				return
			}
			for path, want := range map[string]string{g.RootfsPath: configData, c.RootfsPath: strings.Replace(configData, "13453", "14453", 1)} {
				b, e := os.ReadFile(filepath.Join(path, file))
				if e != nil || string(b) != want {
					t.Fatalf("unexpected configuration %q, %v", b, e)
				}
			}
			write(strings.Replace(configData, "127.0.0.1", "0.0.0.0", 1))
			if _, err = a.restoreCopy(snap("custom"), protocol.BackupChunk{Name: "custom", Port: 13451}); err == nil || !strings.Contains(err.Error(), customError) {
				t.Fatal(err)
			}
			t.Log("HTTP port remapped. Original and test device preserved. Custom block rejected.")
		})
	}
}
