package controller

import (
	"bytes"
	"context"
	"io"
	"testing"
)

type testLUN struct {
	data   []byte
	writes int
	failAt int
}

func (s *testLUN) ReadBlocks(_ context.Context, lun, lba uint64, n, size uint32) ([]byte, error) {
	if lun != 3 || size != 512 || n > 256 || lba+uint64(n) > uint64(len(s.data)/512) {
		return nil, io.ErrUnexpectedEOF
	}
	return s.data[lba*512 : (lba+uint64(n))*512], nil
}
func (s *testLUN) WriteBlocks(ctx context.Context, lun, lba uint64, n, size uint32, b []byte) error {
	dst, err := s.ReadBlocks(ctx, lun, lba, n, size)
	if err != nil {
		return err
	}
	s.writes++
	if s.writes == s.failAt || len(b) != len(dst) {
		return io.ErrShortWrite
	}
	copy(dst, b)
	return nil
}
func (s *testLUN) SynchronizeCache(context.Context, uint64) error { return io.ErrClosedPipe }

func TestISCSISimulatedLUN(t *testing.T) {
	payload := bytes.Repeat([]byte{0xac}, 257*512)
	store := &testLUN{data: make([]byte, len(payload)+4096), failAt: 2}
	d := &lunDevice{client: store, lun: 3}
	if _, err := d.Seek(3584, io.SeekStart); err == nil {
		t.Fatal("header writable")
	}
	if _, err := d.Seek(4096, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if n, err := d.Write(payload); n != 128<<10 || err != io.ErrShortWrite {
		t.Fatal(n, err)
	}
	if n, err := d.Write(payload[128<<10:]); n != 512 || err != nil {
		t.Fatal(n, err)
	}
	if !bytes.Equal(store.data[:4096], make([]byte, 4096)) {
		t.Fatal("damaged header")
	}
	disk := shareDisk{d, int64(len(payload)), d.flush, func() {}}
	got := make([]byte, len(payload))
	if n, err := disk.ReadAt(got, 0); err != nil || n != len(payload) || !bytes.Equal(got, payload) {
		t.Fatal(n, err)
	}
	if d.flush() != io.ErrClosedPipe {
		t.Fatal("lost cache flush failure")
	}
}
