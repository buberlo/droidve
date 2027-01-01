package serverbackup

import (
	"archive/tar"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/smbshare"
)

func TestSMBRulePolicy(t *testing.T) {
	login := smbshare.Login{Host: "192.168.1.20", Share: "Fixture", User: "fixture-user", Password: "fixture-password", Domain: "fixture-domain"}
	q := SMBFolder{Login: login, Folder: "Movies", MountOnly: true}
	var inv Inventory
	if err := networkFolders(tar.NewWriter(io.Discard), &inv, []SMBFolder{q}); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(inv)
	if err != nil || strings.Contains(string(data), "fixture-") || len(inv.MountOnly) != 1 || inv.MountOnly[0].Volume != "smb://192.168.1.20:445/Fixture" {
		t.Fatal("unsafe or missing reference")
	}
	for _, name := range []string{"../outside", "a/../b", "x\\y", "photos:stream", "/root", "./a", "file."} {
		bad := q
		bad.Folder = name
		if networkFolders(nil, &Inventory{}, []SMBFolder{bad}) == nil {
			t.Fatal("accepted", name)
		}
	}
	for _, name := range []string{"movies", "Movies/sub", "."} {
		bad := q
		bad.MountOnly = false
		bad.Folder = name
		for _, rules := range [][]SMBFolder{{bad, q}, {q, bad}} {
			if err := networkFolders(nil, &Inventory{}, rules); err == nil || !strings.Contains(err.Error(), "overlapping") {
				t.Fatal("expected overlap before dialing", err)
			}
		}
	}
}

func TestNFSRulePolicy(t *testing.T) {
	var q NFSFolder
	q.Host, q.Share, q.Folder, q.MountOnly = "192.168.1.20", "/media", "Movies", true
	q.UID, q.GID = 1000, 1001
	var inv Inventory
	if err := nfsFolders(nil, &inv, []NFSFolder{q}); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(inv)
	if err != nil || len(inv.MountOnly) != 1 || strings.Contains(string(data), "1000") || strings.Contains(string(data), "1001") {
		t.Fatal("unsafe or missing NFS reference")
	}
	for _, p := range []string{"../outside", "a/../b", "x\\y", "/root", "./a", "file."} {
		bad := q
		bad.Folder = p
		if nfsFolders(nil, &Inventory{}, []NFSFolder{bad}) == nil {
			t.Fatal("accepted", p)
		}
	}
	nested := q
	nested.Share, nested.Folder, nested.MountOnly = "/media/Movies", "Trip", false
	for _, rules := range [][]NFSFolder{{nested, q}, {q, nested}} {
		if err := nfsFolders(nil, &Inventory{}, rules); err == nil || !strings.Contains(err.Error(), "overlapping") {
			t.Fatal("expected overlap before dialing", err)
		}
	}
}

func TestBlockSourcePolicy(t *testing.T) {
	var q BlockSource
	q.Host, q.Share, q.Initiator = "192.168.1.40", "iqn.2026-01.de.droidve:target", "iqn.2026-01.de.droidve:source"
	q.Label = "iSCSI-" + strings.Repeat("a", 32)
	q.User, q.Password = "fixture-user", "fixture-password"
	q.MountOnly = true
	var inv Inventory
	if err := blockSources(nil, &inv, []BlockSource{q}); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(inv)
	if err != nil || len(inv.MountOnly) != 1 || strings.Contains(string(b), "fixture-") || strings.Contains(string(b), q.Initiator) || inv.MountOnly[0].Volume != "iscsi://192.168.1.40:3260/"+q.Share+"/0" {
		t.Fatal("unsafe or missing LUN reference")
	}
	for _, change := range []func(*BlockSource){
		func(d *BlockSource) { d.Label = "../outside" },
		func(d *BlockSource) { d.Host = "203.0.113.1" },
		func(d *BlockSource) { d.Share = "bad" },
		func(d *BlockSource) { d.MountOnly = false },
		func(d *BlockSource) { d.MountOnly = false; d.OfflineConfirmed = true; d.Password = "" },
	} {
		bad := q
		change(&bad)
		if blockSources(nil, &Inventory{}, []BlockSource{bad}) == nil {
			t.Fatal("unsafe block source")
		}
	}
	dup := q
	dup.Label = "iSCSI-" + strings.Repeat("b", 32)
	dup.Port = 3260
	if blockSources(nil, &Inventory{}, []BlockSource{q, dup}) == nil {
		t.Fatal("duplicate LUN")
	}
	dup = q
	dup.LUN = 1
	if blockSources(nil, &Inventory{}, []BlockSource{q, dup}) == nil {
		t.Fatal("duplicate disk ID")
	}
}
