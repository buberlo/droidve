package controller

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/pojntfx/go-nbd/pkg/server"
)

func TestNetworkImage(t *testing.T) {
	label := "SMB-0123456789abcdef0123456789abcdef"
	q := shareRequest{Protocol: "SMB", Host: "192.168.1.50", Share: "VMs", File: label + ".dve", User: "test", Password: "test"}
	if !q.valid() {
		t.Fatal("valid share rejected")
	}
	for _, host := range []string{"127.0.0.1", "169.254.1.1", "::1", "not-an-ip"} {
		q.Host = host
		if q.valid() {
			t.Fatal(host)
		}
	}
	f, err := os.CreateTemp(t.TempDir(), "disk")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate((1 << 30) + 4096); err != nil {
		t.Fatal(err)
	}
	disk := &shareDisk{f, 1 << 30, f.Sync, func() {}}
	if disk.verify(label) {
		t.Fatal("blank medium accepted")
	}
	if _, err = fmt.Fprintf(f, "DroidVE disk v1\n%s\n1\n", label); err != nil {
		t.Fatal(err)
	}
	if !disk.verify(label) {
		t.Fatal("header rejected")
	}
	if _, err = disk.WriteAt([]byte("bad"), -1); err == nil {
		t.Fatal("negative offset")
	}
	if _, err = disk.WriteAt([]byte("bad"), (1<<30)-1); err == nil {
		t.Fatal("overflow")
	}
	ioTool, err := exec.LookPath("qemu-io")
	if err != nil {
		t.Skip("qemu-io not installed")
	}
	dir, err := os.MkdirTemp("/tmp", "dvenbd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	addr := filepath.Join(dir, "disk")
	lis, err := net.ListenUnix("unix", &net.UnixAddr{Name: addr, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	done := make(chan error, 1)
	go func() {
		c, err := lis.Accept()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		done <- server.Handle(c, []*server.Export{{Name: "", Backend: disk}}, &server.Options{SupportsMultiConn: true, MaximumRequestSize: 8 << 20, MaximumBlockSize: 8 << 20})
	}()
	out, err := exec.Command(ioTool, "-f", "raw", "-c", "write -P 0x6a 0 65536", "-c", "flush", "-c", "read -P 0x6a 0 65536", "nbd+unix:///?socket="+addr).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if !disk.verify(label) {
		t.Fatal("header overwritten")
	}
	var b [1]byte
	if _, err = f.ReadAt(b[:], 4096); err != nil || b[0] != 0x6a {
		t.Fatal("wrong offset")
	}
}

type shortSectorReader struct {
	*os.File
	end int64
}

func (r shortSectorReader) ReadAt(buf []byte, off int64) (int, error) {
	n, err := r.File.ReadAt(buf[:min(512, len(buf))], off)
	if off+int64(n) == r.end {
		return n, io.EOF
	}
	return n, err
}

func TestFinalNetworkSectors(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "disk")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want := bytes.Repeat([]byte{0x3c}, 1024)
	if _, err := f.WriteAt(want, 4096); err != nil {
		t.Fatal(err)
	}
	d := shareDisk{file: shortSectorReader{f, 5120}, capacity: 1024}
	got := make([]byte, len(want))
	if n, err := d.ReadAt(got, 0); n != len(got) || err != nil || !bytes.Equal(got, want) {
		t.Fatalf("complete final sector: %d %v", n, err)
	}
	d.file = shortSectorReader{f, 4608}
	if n, err := d.ReadAt(got, 0); n != 512 || err != io.EOF {
		t.Fatalf("premature EOF: %d %v", n, err)
	}
}

func TestDirectStorageProfiles(t *testing.T) {
	q := shareRequest{Host: "192.168.1.3", Protocol: "iSCSI", Share: "iqn.2026-12.example:disk", Initiator: "iqn.2026-12.example:tablet", File: "iSCSI-0123456789abcdef0123456789abcdef.dve"}
	if !q.valid() {
		t.Fatal("valid dedicated LUN rejected")
	}
	q.User = "test"
	if q.valid() {
		t.Fatal("incomplete CHAP accepted")
	}
	q.Password = "test"
	q.Share = "/dev/sda"
	if q.valid() {
		t.Fatal("path accepted for target IQN")
	}
	q = shareRequest{Host: "192.168.1.3", Protocol: "NFS", Share: "/VMs", File: "NFS-0123456789abcdef0123456789abcdef.dve", UID: 1000, GID: 1000}
	if !q.valid() {
		t.Fatal("valid export rejected")
	}
	q.UID = 0
	if q.valid() {
		t.Fatal("root identity accepted")
	}
	q.UID = 1000
	q.Share = "/VMs/../private"
	if q.valid() {
		t.Fatal("unclean path accepted")
	}
}

type stalledSMB struct{ net.Conn }

func (s stalledSMB) ReadAt(b []byte, off int64) (int, error)   { return s.Read(b) }
func (s stalledSMB) Seek(off int64, whence int) (int64, error) { return off, nil }

func TestSMBOperationDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	f := &smbDiskFile{stalledSMB{client}, client, func() error {
		_, err := client.Read(make([]byte, 1))
		return err
	}, 40 * time.Millisecond}
	for _, op := range []string{"read", "write", "flush"} {
		done := make(chan error, 1)
		go func() {
			var err error
			switch op {
			case "read":
				_, err = f.ReadAt(make([]byte, 1), 4096)
			case "write":
				_, err = f.Write([]byte{1})
			case "flush":
				err = f.sync()
			}
			done <- err
		}()
		select {
		case err := <-done:
			if !os.IsTimeout(err) {
				t.Fatalf("%s: expected timeout, got %v", op, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s blocked", op)
		}
		// The idle reader on the same connection must not inherit the deadline.
		server.SetWriteDeadline(time.Now().Add(time.Second))
		go server.Write([]byte{42})
		b := make([]byte, 1)
		if _, err := client.Read(b); err != nil || b[0] != 42 {
			t.Fatalf("%s left stale deadline: %v", op, err)
		}
	}
}

func TestNFSLateSuccessIsNotAcknowledged(t *testing.T) {
	stopped := make(chan struct{})
	f := nfsDiskFile{
		timeout:    20 * time.Millisecond,
		disconnect: func() { close(stopped) },
		commit:     func() error { <-stopped; return nil },
	}
	if err := f.sync(); !os.IsTimeout(err) {
		t.Fatalf("late commit returned %v", err)
	}
	f.commit = func() error { return io.ErrShortWrite }
	if err := f.sync(); err != io.ErrShortWrite {
		t.Fatal(err)
	}
	time.Sleep(2 * f.timeout)
}
