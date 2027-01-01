package controller

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestImageStore(t *testing.T) {
	items, err := trustedImages()
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	h := newVMHost(d)
	var name string
	for _, i := range items {
		if i.Kind == "ISO" {
			name = i.Name
			break
		}
	}
	if name == "" {
		t.Fatal("no signed ISO")
	}
	iso := make([]byte, 40000)
	copy(iso[32769:], "CD001")
	call := func(method, path string, data []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/vms/"+path, bytes.NewReader(data))
		r.Header.Set("X-DroidVE", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("PUT", "media/"+name, iso); w.Code != 400 {
		t.Fatalf("expected rejection: %d", w.Code)
	}
	if w := call("PUT", "media/unlisted.iso", iso); w.Code != 201 {
		t.Fatal(w.Code)
	}
	if err = os.WriteFile(filepath.Join(d, "vms", "media", name), iso, 0600); err != nil {
		t.Fatal(err)
	}
	w := call("POST", "store/verify", nil)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Mismatch")) || !bytes.Contains(w.Body.Bytes(), []byte("Unsigned")) {
		t.Fatal("invalid inventory")
	}
	if (&vmHost{root: filepath.Join(d, "vms")}).checkSignedISO(name) == nil {
		t.Fatal("altered installer accepted")
	}
}
