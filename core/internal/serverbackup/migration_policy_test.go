package serverbackup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

func TestMigrationServicePolicy(t *testing.T) {
	home, drive := t.TempDir(), t.TempDir()
	const config = "files/agent/instances/vm-dns/config.json"
	spec := protocol.InstanceSpec{ID: "vm-dns", Appliance: "pihole", AutoStart: true, AutoUpdate: true, Env: map[string]string{"DVE_DNS_LAN": "15359", "DVE_DNS_PORT": "15650", "DVE_HTTP_PORT": "13499"}, Ports: []protocol.PortMapping{{Name: "http", Guest: 13499}, {Name: "dns", Protocol: "udp", Guest: 15650, LAN: 15359}, {Name: "dns", Protocol: "tcp", Guest: 15650, LAN: 15359}}}
	b, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	write := func(dir, rel, value string) {
		f := filepath.Join(dir, rel)
		if e := os.MkdirAll(filepath.Dir(f), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(home, config, string(b))
	write(home, "files/controller/state.json", "{}")
	write(home, "files/removable-volumes.json", "{}")
	write(drive, "selected/media", "original")
	write(drive, "excluded/private", "private")
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	settings := Settings{SourceConfirmed: true, Recipient: pub, Password: "synthetic transfer password", Mounts: map[string]string{"USB": drive}, Folders: []FolderRule{{Volume: "USB", Folder: "selected"}}}
	archive := filepath.Join(t.TempDir(), "host.dve")
	if err = Export(home, archive, "fixture", settings); err != nil {
		t.Fatal(err)
	}
	write(drive, "selected/media", "newer")
	for _, handover := range []bool{true, false} {
		for _, kit := range []bool{false, true} {
			pass := settings.Password
			if kit {
				pass = secret
			}
			dst := filepath.Join(t.TempDir(), "copy")
			inv, e := Restore(archive, dst, Settings{Password: pass, Kit: kit, SourceConfirmed: handover}, 4<<20)
			if e != nil || !reflect.DeepEqual(inv.Folders, settings.Folders) {
				t.Fatal(e, inv.Folders)
			}
			data, e := os.ReadFile(filepath.Join(dst, config))
			var got protocol.InstanceSpec
			if e != nil || json.Unmarshal(data, &got) != nil {
				t.Fatal("unreadable configuration")
			}
			var want protocol.InstanceSpec
			if err = json.Unmarshal(b, &want); err != nil {
				t.Fatal(err)
			}
			if !handover {
				want.AutoStart = false
				want.AutoUpdate = false
				delete(want.Env, "DVE_DNS_LAN")
				for i := range want.Ports {
					want.Ports[i].LAN = 0
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("incorrect restored service policy: %+v", got)
			}
			_, e = os.Stat(filepath.Join(dst, "files/removable-volumes.json"))
			if (handover && e != nil) || (!handover && !os.IsNotExist(e)) {
				t.Fatal("wrong mount permission policy")
			}
			matches, e := filepath.Glob(filepath.Join(dst, "files/recovered-drives-*/USB"))
			if e != nil || len(matches) != 1 {
				t.Fatal("missing recovery directory")
			}
			if data, e = os.ReadFile(filepath.Join(matches[0], "selected/media")); e != nil || string(data) != "original" {
				t.Fatal("wrong revision")
			}
			if _, e = os.Stat(filepath.Join(matches[0], "excluded")); !os.IsNotExist(e) {
				t.Fatal("included excluded folder")
			}
			if data, e = os.ReadFile(filepath.Join(drive, "selected/media")); e != nil || string(data) != "newer" {
				t.Fatal("overwrote live drive")
			}
			t.Logf("Planned=%t kit=%t. DNS ports, automatic start and updates, mount policy and file selection verified.", handover, kit)
		}
	}
}
