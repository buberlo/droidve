package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
)

func TestMediaStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src := bytes.Repeat([]byte{7}, 65537)
	for _, extra := range []int64{0, 1} {
		stream := &mediaStream{ctx: ctx, source: bytes.NewReader(src), size: int64(len(src)) + extra}
		data, err := io.ReadAll(stream)
		if !bytes.Equal(data, src) || (extra == 0 && err != nil) || (extra == 1 && !errors.Is(err, io.ErrUnexpectedEOF)) {
			t.Fatalf("extra %d: %v", extra, err)
		}
	}
	cancel()
	stream := &mediaStream{ctx: ctx, source: bytes.NewReader(src), size: int64(len(src))}
	if _, err := io.ReadAll(stream); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestShareMediaRejectsInvalidSource(t *testing.T) {
	host := newVMHost(t.TempDir())
	for _, change := range []map[string]any{
		{"File": "../disk.iso"}, {"File": "folder/disk.iso"}, {"File": "disk.dve"},
		{"Host": "0.0.0.0"}, {"Host": "192.168.1.1:445"}, {"Protocol": "iSCSI"},
		{"SHA256": "bad"}, {"UID": 0}, {"Share": "relative"},
	} {
		body := map[string]any{"Protocol": "NFS", "Host": "127.0.0.1", "Port": 18853, "Share": "/", "File": "disk.iso", "UID": 1000, "GID": 1000}
		for k, v := range change {
			body[k] = v
		}
		buf, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "https://localhost/api/v1/vms/media/share", bytes.NewReader(buf))
		req.Header.Set("X-DroidVE", "1")
		w := httptest.NewRecorder()
		host.ServeHTTP(w, req)
		if w.Code != 400 {
			t.Fatalf("%v: %d", change, w.Code)
		}
	}
}
