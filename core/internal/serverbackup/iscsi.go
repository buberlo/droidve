package serverbackup

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"time"

	"github.com/buberlo/droidve/internal/iscsishare"
)

type BlockSource struct {
	iscsishare.Endpoint
	Label                       string
	MountOnly, OfflineConfirmed bool
}

var diskID = regexp.MustCompile("^iSCSI-[a-f0-9]{32}$")

func blockSources(t *tar.Writer, inv *Inventory, sources []BlockSource) error {
	if len(sources) > 32 {
		return fmt.Errorf("too many iSCSI disks")
	}
	endpoints, labels := map[string]bool{}, map[string]bool{}
	for _, q := range sources {
		ip, err := netip.ParseAddr(q.Host)
		if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLoopback() && q.Port >= 1024) || !diskID.MatchString(q.Label) || !iscsishare.IQN.MatchString(q.Share) || len(q.Share) > 223 {
			return fmt.Errorf("invalid iSCSI disk")
		}
		if q.Port == 0 {
			q.Port = 3260
		}
		volume := fmt.Sprintf("iscsi://%s:%d/%s/%d", q.Host, q.Port, q.Share, q.LUN)
		if endpoints[volume] || labels[q.Label] {
			return fmt.Errorf("duplicate iSCSI selection")
		}
		endpoints[volume], labels[q.Label] = true, true
		rule := FolderRule{Volume: volume, Folder: q.Label + ".dve"}
		if q.MountOnly {
			inv.MountOnly = append(inv.MountOnly, rule)
			continue
		}
		if !q.OfflineConfirmed || !iscsishare.IQN.MatchString(q.Initiator) || len(q.Initiator) > 223 || (q.User == "") != (q.Password == "") {
			return fmt.Errorf("stop all writers and check iSCSI login")
		}
		inv.Folders = append(inv.Folders, rule)
	}
	for i, q := range sources {
		if q.MountOnly {
			continue
		}
		if err := q.copyDisk(t, inv); err != nil {
			return fmt.Errorf("iSCSI disk %d: %w", i+1, err)
		}
	}
	return nil
}

func (q BlockSource) copyDisk(t *tar.Writer, inv *Inventory) error {
	session, size, err := q.Dial()
	if err != nil {
		return err
	}
	defer session.Close()
	capacity := size - 4096
	if capacity < 1<<30 || capacity%(1<<30) != 0 {
		return fmt.Errorf("invalid DroidVE capacity")
	}
	read := func(off, n int64) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		data, err := session.SCSI().ReadBlocks(ctx, uint64(q.LUN), uint64(off/512), uint32(n/512), 512)
		if err == nil && int64(len(data)) != n {
			return nil, io.ErrUnexpectedEOF
		}
		return data, err
	}
	var expected [4096]byte
	copy(expected[:], fmt.Sprintf("DroidVE disk v1\n%s\n%d\n", q.Label, capacity>>30))
	verify := func() error {
		b, e := read(0, 4096)
		if e != nil {
			return e
		}
		if !bytes.Equal(b, expected[:]) {
			return fmt.Errorf("DroidVE disk identity mismatch")
		}
		return nil
	}
	if err = verify(); err != nil {
		return err
	}
	dir := "files/recovered-iscsi-" + inv.Created.Format("20060102T150405.000000000") + "-" + q.Label
	if err = t.WriteHeader(&tar.Header{Name: dir, Mode: 0700, Typeflag: tar.TypeDir}); err != nil {
		return err
	}
	if err = t.WriteHeader(&tar.Header{Name: dir + "/" + q.Label + ".dve", Mode: 0600, Size: size}); err != nil {
		return err
	}
	if _, err = t.Write(expected[:]); err != nil {
		return err
	}
	for off := int64(4096); off < size; {
		n := min(int64(128<<10), size-off)
		b, e := read(off, n)
		if e != nil {
			return e
		}
		if _, e = t.Write(b); e != nil {
			return e
		}
		off += n
	}
	if err = verify(); err != nil {
		return err
	}
	inv.Files++
	inv.Bytes += size
	return nil
}
