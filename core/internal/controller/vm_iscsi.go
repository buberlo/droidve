package controller

import (
	"context"
	"github.com/buberlo/droidve/internal/iscsishare"
	"io"
	"os"
	"time"
)

var iqnPattern = iscsishare.IQN

// Only accept an existing dedicated, 512-byte-sector LUN backed by a
// provisioned .dve image. Its identifier must match before publishing it.
// No initialization, format, discovery or arbitrary command endpoint.
func (q shareRequest) openLUN() (*shareDisk, error) {
	endpoint := iscsishare.Endpoint{Host: q.Host, Port: q.Port, Share: q.Share, Initiator: q.Initiator, LUN: q.LUN, User: q.User, Password: q.Password}
	session, size, err := endpoint.Dial()
	if err != nil {
		return nil, err
	}
	device := &lunDevice{client: session.SCSI(), lun: uint64(q.LUN)}
	return &shareDisk{device, size - 4096, device.flush, func() { session.Close() }}, nil
}

type lunIO interface {
	ReadBlocks(context.Context, uint64, uint64, uint32, uint32) ([]byte, error)
	WriteBlocks(context.Context, uint64, uint64, uint32, uint32, []byte) error
	SynchronizeCache(context.Context, uint64) error
}

type lunDevice struct {
	client lunIO
	lun    uint64
	offset int64
}

func (d *lunDevice) Seek(off int64, whence int) (int64, error) {
	if whence != io.SeekStart || off < 4096 || off%512 != 0 {
		return 0, os.ErrInvalid
	}
	d.offset = off
	return off, nil
}
func (d *lunDevice) flush() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return d.client.SynchronizeCache(ctx, d.lun)
}
func (d *lunDevice) ReadAt(buf []byte, off int64) (int, error) {
	if off < 0 || off%512 != 0 || len(buf)%512 != 0 {
		return 0, os.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	n := min(len(buf), 128<<10)
	data, err := d.client.ReadBlocks(ctx, d.lun, uint64(off/512), uint32(n/512), 512)
	if err != nil {
		return 0, err
	}
	if len(data) != n {
		return 0, io.ErrUnexpectedEOF
	}
	return copy(buf, data), nil
}
func (d *lunDevice) Write(buf []byte) (int, error) {
	if d.offset < 4096 || d.offset%512 != 0 || len(buf)%512 != 0 {
		return 0, os.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := 0
	for done < len(buf) {
		n := min(len(buf)-done, 128<<10)
		if err := d.client.WriteBlocks(ctx, d.lun, uint64(d.offset/512), uint32(n/512), 512, buf[done:done+n]); err != nil {
			return done, err
		}
		d.offset += int64(n)
		done += n
	}
	return done, nil
}
