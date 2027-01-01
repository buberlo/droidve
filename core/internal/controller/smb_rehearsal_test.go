package controller

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"github.com/buberlo/droidve/internal/nfsshare"
	"github.com/buberlo/droidve/internal/serverbackup"
	"github.com/buberlo/droidve/internal/smbshare"
	"github.com/buberlo/droidve/internal/vault"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Use only with a fresh disposable loopback share. The fixture ID is supplied
// by the test harness and must match the dedicated disk header before writes.
func TestSMBRehearsal(t *testing.T) {
	rehearseShare(t, "SMB")
}
func TestNFSRehearsal(t *testing.T) { rehearseShare(t, "NFS") }
func rehearseShare(t *testing.T, protocol string) {
	port, err := strconv.ParseUint(os.Getenv("DVE_"+protocol+"_FIXTURE_PORT"), 10, 16)
	if err != nil || port < 1024 {
		t.Skip("no temporary share")
	}
	label := os.Getenv("DVE_" + protocol + "_FIXTURE_ID")
	q := shareRequest{Host: "127.0.0.1", Port: uint16(port), Protocol: "SMB", Share: "Fixture", User: "a", Password: "a", File: label + ".dve"}
	if protocol == "NFS" {
		q.Protocol = "NFS"
		q.Share = "/"
		q.UID = 1000
		q.GID = 1000
		q.User = ""
		q.Password = ""
	}
	if !q.valid() {
		t.Fatal("invalid fixture")
	}
	disk, err := q.open()
	if err != nil {
		t.Fatal(err)
	}
	defer disk.release()
	if !disk.verify(label) || disk.capacity != 1<<30 {
		t.Fatal("wrong fixture")
	}
	t.Log(protocol + " image header and 1 GiB capacity verified")
	input := bufio.NewScanner(os.Stdin)
	expected, actual := sha256.New(), sha256.New()
	block := make([]byte, 1<<20)
	for i := 0; i < 100; i++ {
		for j := range block {
			block[j] = byte(i + 1)
		}
		if i == 50 {
			t.Log(protocol + " interrupt at 50 MiB")
			if !input.Scan() || input.Text() != "offline" {
				t.Fatal("missing disconnect")
			}
			if _, err = disk.WriteAt(block, int64(i+1)<<20); err == nil {
				t.Fatal("offline write acknowledged")
			}
			if _, err = disk.ReadAt(make([]byte, 4096), 1<<20); err == nil {
				t.Fatal("offline read acknowledged")
			}
			t.Log(protocol + " offline I/O rejected, reconnect requested")
			if !input.Scan() || input.Text() != "online" {
				t.Fatal("missing reconnect")
			}
			disk, err = q.open()
			if err != nil {
				t.Fatal(err)
			}
			defer disk.release()
			if !disk.verify(label) || disk.capacity != 1<<30 {
				t.Fatal("unexpected replacement disk")
			}
		}
		expected.Write(block)
		if n, err := disk.WriteAt(block, int64(i+1)<<20); err != nil || n != len(block) {
			t.Fatal(err)
		}
		if (i+1)%25 == 0 {
			t.Logf(protocol+" %d MiB written and flushed", i+1)
		}
	}
	t.Log(protocol + " restart requested")

	if !input.Scan() || input.Text() != "restarted" {
		t.Fatal("missing server restart")
	}
	if _, err = disk.ReadAt(block, 1<<20); err == nil {
		t.Fatal("stale handle accepted")
	}
	if _, err = disk.WriteAt(block, 1<<20); err == nil {
		t.Fatal("stale write acknowledged")
	}
	t.Log(protocol + " stale handle rejected for reads and writes")
	again, err := q.open()
	if err != nil {
		t.Fatal(err)
	}
	defer again.release()
	if !again.verify(label) {
		t.Fatal("lost header")
	}
	for i := 0; i < 100; i++ {
		clear(block)
		if n, err := again.ReadAt(block, int64(i+1)<<20); err != nil || n != len(block) {
			t.Fatal(err)
		}
		actual.Write(block)
		for _, v := range block {
			if v != byte(i+1) {
				t.Fatalf("mismatch at block %d", i)
			}
		}
	}
	if !bytes.Equal(expected.Sum(nil), actual.Sum(nil)) {
		t.Fatal("digest mismatch")
	}
	t.Logf("%s 100 MiB readback matched after reconnect SHA-256 %x", protocol, actual.Sum(nil))
	payload := bytes.Repeat([]byte("dve-test"), 8192)
	buf := make([]byte, len(payload))
	q.File = "sample.iso"
	src, size, release, err := q.openMedia()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if size != int64(len(payload)) {
		t.Fatal("wrong media size")
	}
	if _, err = io.ReadFull(io.NewSectionReader(src, 0, size), buf); err != nil || !bytes.Equal(buf, payload) {
		t.Fatal("media readback", err)
	}
	t.Log(protocol + " read-only media bytes matched")

	home := t.TempDir()
	if err = os.MkdirAll(filepath.Join(home, "files/controller"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, "files/controller/state.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	pub, secret, err := vault.Kit()
	if err != nil {
		t.Fatal(err)
	}
	login := smbshare.Login{Host: q.Host, Port: q.Port, Share: q.Share, User: q.User, Password: q.Password}
	cfg := serverbackup.Settings{Password: "disposable test fixture", Recipient: pub, SMB: []serverbackup.SMBFolder{{Login: login, Folder: "Photos"}, {Login: login, Folder: "Movies", MountOnly: true}}}
	if protocol == "NFS" {
		export := nfsshare.Export{Host: q.Host, Port: q.Port, Share: q.Share, UID: q.UID, GID: q.GID}
		cfg.SMB = nil
		cfg.NFS = []serverbackup.NFSFolder{{Export: export, Folder: "Photos"}, {Export: export, Folder: "Movies", MountOnly: true}}
	}
	base := t.TempDir()
	archive := filepath.Join(base, "encrypted.dve")
	if err = serverbackup.Export(home, archive, "fixture", cfg); err != nil {
		t.Fatal(err)
	}
	t.Log(protocol + " disconnect for restore")
	if !input.Scan() || input.Text() != "offline" {
		t.Fatal("missing shutdown")
	}
	dest := filepath.Join(base, "restore")
	inv, err := serverbackup.Restore(archive, dest, serverbackup.Settings{Password: secret, Kit: true}, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.MountOnly) != 1 || inv.MountOnly[0].Folder != "Movies" || len(inv.Folders) != 1 || inv.Files != 3 {
		t.Fatal("wrong selection", inv.Files)
	}
	dirs, _ := filepath.Glob(filepath.Join(dest, "files/recovered-"+strings.ToLower(protocol)+"-*"))
	if len(dirs) != 1 {
		t.Fatal("missing network data")
	}
	got, err := os.ReadFile(filepath.Join(dirs[0], "Photos/Trip/sample.bin"))
	if err != nil || !bytes.Equal(got, bytes.Repeat([]byte("photo123"), 65536)) {
		t.Fatal("restored file mismatch", err)
	}
	t.Log(protocol + " offline Recovery Kit restore matched 512 KiB, Movies path only")
}
