package controller

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/buberlo/droidve/internal/iscsishare"
	"github.com/buberlo/droidve/internal/serverbackup"
	"github.com/buberlo/droidve/internal/vault"
)

func TestISCSIBackup(t *testing.T) {
	port, e := strconv.ParseUint(os.Getenv("DVE_ISCSI_PORT"), 10, 16)
	if e != nil || port < 1024 {
		t.Skip("no temporary iSCSI target")
	}
	label := os.Getenv("DVE_ISCSI_LABEL")
	q := serverbackup.BlockSource{Endpoint: iscsishare.Endpoint{Host: "127.0.0.1", Port: uint16(port), Share: "iqn.2016-09.com.gotgt.gostor:02:example-tgt-0", Initiator: "iqn.2026-01.de.droidve:fixture"}, Label: label, OfflineConfirmed: true}
	home, base := t.TempDir(), t.TempDir()
	if e = os.MkdirAll(filepath.Join(home, "files/controller"), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(home, "files/controller/state.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	pub, key, e := vault.Kit()
	if e != nil {
		t.Fatal(e)
	}
	cfg := serverbackup.Settings{Password: "disposable test fixture", Recipient: pub, ISCSI: []serverbackup.BlockSource{q}}
	cfg.ISCSI[0].Label = "iSCSI-" + strings.Repeat("0", 32)
	if e = serverbackup.Export(home, filepath.Join(base, "bad"), "fixture", cfg); e == nil || !strings.Contains(e.Error(), "identity mismatch") {
		t.Fatal("iSCSI identity check", e)
	}
	t.Log("iSCSI mismatched disk ID rejected")
	cfg.ISCSI[0] = q
	archive := filepath.Join(base, "encrypted.dve")
	t.Log("iSCSI reading 1 GiB and 4096 byte header")
	if e = serverbackup.Export(home, archive, "fixture", cfg); e != nil {
		t.Fatal("iSCSI export", e)
	}
	t.Log("iSCSI disconnect for restore")
	input := bufio.NewScanner(os.Stdin)
	if !input.Scan() || input.Text() != "offline" {
		t.Fatal("missing shutdown")
	}
	dest := filepath.Join(base, "restore")
	inv, e := serverbackup.Restore(archive, dest, serverbackup.Settings{Password: key, Kit: true}, 2<<30)
	if e != nil {
		t.Fatal("iSCSI restore", e)
	}
	if len(inv.Folders) != 1 || inv.Folders[0].Folder != label+".dve" {
		t.Fatal("iSCSI inventory")
	}
	files, _ := filepath.Glob(filepath.Join(dest, "files/recovered-iscsi-*", label+".dve"))
	if len(files) != 1 {
		t.Fatal("iSCSI missing disk")
	}
	f, e := os.Open(files[0])
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, f)
	if e != nil || n != (1<<30)+4096 || fmt.Sprintf("%x", h.Sum(nil)) != os.Getenv("DVE_ISCSI_SHA") {
		t.Fatal("iSCSI digest mismatch", e)
	}
	t.Log("iSCSI offline Recovery Kit restore matched all 1073745920 bytes")
}

// Requires a unique, disposable loopback LUN created by check_iscsi_backup.py.
func TestISCSITransfer(t *testing.T) {
	port, e := strconv.ParseUint(os.Getenv("DVE_ISCSI_PORT"), 10, 16)
	if e != nil || port < 1024 || os.Getenv("DVE_ISCSI_DISPOSABLE") != "yes" {
		t.Skip("no disposable LUN")
	}
	label := os.Getenv("DVE_ISCSI_LABEL")
	q := shareRequest{Protocol: "iSCSI", Host: "127.0.0.1", Port: uint16(port), File: label + ".dve", Share: "iqn.2016-09.com.gotgt.gostor:02:example-tgt-0", Initiator: "iqn.2026-01.de.droidve:fixture"}
	if !q.valid() {
		t.Fatal("invalid fixture")
	}
	open := func() *shareDisk {
		d, err := q.open()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.release)
		if d.capacity != 1<<30 || !d.verify(label) {
			t.Fatal("unexpected LUN")
		}
		return d
	}
	d := open()
	input := bufio.NewScanner(os.Stdin)
	syncPoint := func(action, reply string) {
		t.Log("iSCSI " + action)
		if !input.Scan() || input.Text() != reply {
			t.Fatal("missing fixture acknowledgement")
		}
	}
	buf := make([]byte, 1<<20)
	expected, actual := sha256.New(), sha256.New()
	for i := 0; i < 100; i++ {
		for j := range buf {
			buf[j] = byte(i + 1)
		}
		off := int64(i) << 20
		if i == 50 {
			syncPoint("disconnect at 50 MiB", "offline")
			if _, err := d.WriteAt(buf, off); err == nil {
				t.Fatal("offline write acknowledged")
			}
			if _, err := d.ReadAt(buf, 0); err == nil {
				t.Fatal("offline read acknowledged")
			}
			t.Log("iSCSI disconnected reads and writes rejected")
			syncPoint("reconnect requested", "online")
			d = open()
			for j := range buf {
				buf[j] = byte(i + 1)
			}
		}
		if n, err := d.WriteAt(buf, off); n != len(buf) || err != nil {
			t.Fatal("write", i, n, err)
		}
		expected.Write(buf)
	}
	t.Log("iSCSI 100 MiB written and flushed")
	for i := 0; i < 100; i++ {
		clear(buf)
		if n, err := d.ReadAt(buf, int64(i)<<20); n != len(buf) || err != nil {
			t.Fatal("read", i, n, err)
		}
		actual.Write(buf)
	}
	if string(expected.Sum(nil)) != string(actual.Sum(nil)) {
		t.Fatal("content mismatch")
	}
	t.Logf("iSCSI 100 MiB SHA-256 %x", actual.Sum(nil))
}
