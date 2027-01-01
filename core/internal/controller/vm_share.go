package controller

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/nfsshare"
	"github.com/buberlo/droidve/internal/smbshare"
	"github.com/hirochachacha/go-smb2"
	"github.com/pojntfx/go-nbd/pkg/server"
	"github.com/willscott/go-nfs-client/nfs"
)

// Only a pre-provisioned DroidVE image is eligible. A share is never exposed
// to the guest. The handle is closed after one boot or an idle timeout.
type shareRequest struct {
	LUN                                                 uint16
	Initiator                                           string
	Port                                                uint16
	Protocol, Host, Share, File, User, Password, Domain string
	UID, GID                                            uint32
}
type shareFile interface {
	io.ReaderAt
	io.WriteSeeker
}

// A single NBD client issues these operations serially. Limit the entire
// SMB exchange (including a flush), without expiring an idle attached disk.
type smbDiskFile struct {
	shareFile
	conn    net.Conn
	flush   func() error
	timeout time.Duration
}

func (f *smbDiskFile) begin() error {
	return f.conn.SetDeadline(time.Now().Add(f.timeout))
}

func (f *smbDiskFile) ReadAt(buf []byte, off int64) (int, error) {
	if err := f.begin(); err != nil {
		return 0, err
	}
	defer f.conn.SetDeadline(time.Time{})
	return f.shareFile.ReadAt(buf, off)
}

func (f *smbDiskFile) Write(buf []byte) (int, error) {
	if err := f.begin(); err != nil {
		return 0, err
	}
	defer f.conn.SetDeadline(time.Time{})
	return f.shareFile.Write(buf)
}

func (f *smbDiskFile) sync() error {
	if err := f.begin(); err != nil {
		return err
	}
	defer f.conn.SetDeadline(time.Time{})
	return f.flush()
}

// The NFS RPC client normally retries an unanswered call up to 100 times.
// Close this mount on timeout and wait for the in-flight call to unwind.
// Returning early could let it mutate a buffer or disk after reconnect.
type nfsDiskFile struct {
	shareFile
	commit     func() error
	disconnect func()
	timeout    time.Duration
}

func (f *nfsDiskFile) run(op func() (int, error)) (int, error) {
	stopped := make(chan struct{})
	timer := time.AfterFunc(f.timeout, func() {
		f.disconnect()
		close(stopped)
	})
	n, err := op()
	if !timer.Stop() {
		<-stopped
		return n, os.ErrDeadlineExceeded
	}
	return n, err
}

func (f *nfsDiskFile) ReadAt(buf []byte, off int64) (int, error) {
	return f.run(func() (int, error) { return f.shareFile.ReadAt(buf, off) })
}

func (f *nfsDiskFile) Write(buf []byte) (int, error) {
	return f.run(func() (int, error) { return f.shareFile.Write(buf) })
}

func (f *nfsDiskFile) sync() error {
	_, err := f.run(func() (int, error) { return 0, f.commit() })
	return err
}

type shareDisk struct {
	file     shareFile
	capacity int64
	flush    func() error
	release  func()
}

func (d *shareDisk) Size() (int64, error) { return d.capacity, nil }
func (d *shareDisk) Sync() error          { return d.flush() }
func (d *shareDisk) ReadAt(buf []byte, off int64) (int, error) {
	if off < 0 || off > d.capacity-int64(len(buf)) {
		return 0, os.ErrInvalid
	}
	// NFS can cap a read at RTMax and return EOF together with a complete final sector.
	for done := 0; done < len(buf); {
		n, err := d.file.ReadAt(buf[done:], off+4096+int64(done))
		done += n
		if err != nil && !(err == io.EOF && done == len(buf)) {
			return done, err
		}
		if n == 0 {
			return done, io.ErrNoProgress
		}
	}
	return len(buf), nil
}
func (d *shareDisk) WriteAt(buf []byte, off int64) (int, error) {
	if off < 0 || off > d.capacity-int64(len(buf)) {
		return 0, os.ErrInvalid
	}
	if _, err := d.file.Seek(off+4096, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := d.file.Write(buf)
	if err == nil && n != len(buf) {
		err = io.ErrShortWrite
	}
	// The server exposes no volatile write cache. Acknowledge durable writes only.
	if err == nil {
		err = d.Sync()
	}
	return n, err
}
func (d *shareDisk) verify(label string) bool {
	if d.capacity < 1<<30 || d.capacity > 256<<30 || d.capacity%(1<<30) != 0 {
		return false
	}
	var got, expected [4096]byte
	copy(expected[:], fmt.Sprintf("DroidVE disk v1\n%s\n%d\n", label, d.capacity>>30))
	n, err := d.file.ReadAt(got[:], 0)
	return err == nil && n == 4096 && bytes.Equal(got[:], expected[:])
}
func (q shareRequest) valid() bool {
	label := strings.TrimSuffix(q.File, ".dve")
	return volumeName.MatchString(label) && strings.HasPrefix(label, q.Protocol+"-") && q.File == label+".dve" && q.validEndpoint()
}

func (q shareRequest) validEndpoint() bool {
	ip := net.ParseIP(q.Host)
	if ip.To4() == nil || !(ip.IsPrivate() || q.Host == "127.0.0.1" && q.Port >= 1024) || q.Share == "" || strings.ContainsAny(q.Share, "\\\r\n\x00") || len(q.Share) > 256 {
		return false
	}
	switch q.Protocol {
	case "SMB":
		return !strings.Contains(q.Share, "/") && q.User != "" && q.Password != ""
	case "iSCSI":
		return iqnPattern.MatchString(q.Share) && iqnPattern.MatchString(q.Initiator) && (q.User == "") == (q.Password == "")
	case "NFS":
		return path.IsAbs(q.Share) && path.Clean(q.Share) == q.Share && q.UID > 0 && q.GID > 0
	}
	return false
}
func (q shareRequest) mountNFS() (*nfs.Target, error) {
	return (nfsshare.Export{Host: q.Host, Share: q.Share, Port: q.Port, UID: q.UID, GID: q.GID}).Mount()
}

func (q shareRequest) mountSMB() (*smb2.Share, net.Conn, func(), error) {
	return (smbshare.Login{Host: q.Host, Share: q.Share, Port: q.Port, Domain: q.Domain, User: q.User, Password: q.Password}).Mount()
}

func (q shareRequest) open() (*shareDisk, error) {
	if q.Protocol == "iSCSI" {
		return q.openLUN()
	}
	if q.Protocol == "NFS" {
		target, err := q.mountNFS()
		if err != nil {
			return nil, err
		}
		info, _, err := target.Lookup(q.File)
		if err != nil || !info.Mode().IsRegular() {
			target.Close()
			return nil, os.ErrInvalid
		}
		f, err := target.Open(q.File)
		if err != nil {
			target.Close()
			return nil, err
		}
		// In go-nfs-client v0.0.1 File.Close is a COMMIT RPC only. Target.Close
		// releases the transport. Confirm COMMIT before acknowledging writes.
		bounded := &nfsDiskFile{f, f.Close, target.Close, 20 * time.Second}
		return &shareDisk{bounded, info.Size() - 4096, bounded.sync, target.Close}, nil
	}
	share, conn, release, err := q.mountSMB()
	if err != nil {
		return nil, err
	}
	file, err := share.OpenFile(q.File, os.O_RDWR, 0)
	if err != nil {
		conn.Close()
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		conn.Close()
		return nil, os.ErrInvalid
	}
	conn.SetDeadline(time.Time{})
	bounded := &smbDiskFile{file, conn, file.Sync, 20 * time.Second}
	return &shareDisk{bounded, info.Size() - 4096, bounded.sync, func() {
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		file.Close()
		release()
	}}, nil
}

func (h *vmHost) connectShare(w http.ResponseWriter, r *http.Request) {
	var q shareRequest
	if decodeJSON(r, &q) != nil || !q.valid() {
		writeError(w, 400, "Choose a private IPv4 address, share and dedicated .dve image")
		return
	}
	label := strings.TrimSuffix(q.File, ".dve")
	// Avoid opening a second session to an in-use block device. Recheck
	// after dialing because another connection can win the race.
	h.Lock()
	connected := h.peers[label] != 0
	h.Unlock()
	if connected {
		writeError(w, 409, "Disk already connected or still disconnecting")
		return
	}
	disk, err := q.open()
	if err != nil {
		writeError(w, 409, "Unable to open the existing network image")
		return
	}
	if !disk.verify(label) {
		disk.release()
		writeError(w, 409, "Disk identity or size mismatch")
		return
	}
	h.Lock()
	if h.peers[label] != 0 {
		h.Unlock()
		disk.release()
		writeError(w, 409, "Disk already connected")
		return
	}
	location := h.bridgePath(label)
	os.Remove(location)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: location, Net: "unix"})
	if err != nil {
		h.Unlock()
		disk.release()
		writeError(w, 500, "Unable to attach disk")
		return
	}
	h.peers[label] = int(disk.capacity >> 30)
	h.Unlock()
	go func() {
		defer disk.release()
		defer h.disconnectPeer(label, listener)
		listener.SetDeadline(time.Now().Add(15 * time.Minute))
		c, err := listener.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = server.Handle(c, []*server.Export{{Name: "", Backend: disk}}, &server.Options{SupportsMultiConn: true, MaximumRequestSize: 8 << 20, MaximumBlockSize: 8 << 20})
	}()
	writeJSON(w, 200, label)
}
