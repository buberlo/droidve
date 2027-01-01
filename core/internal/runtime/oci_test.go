package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"github.com/buberlo/droidve/internal/protocol"
	"os"
	"testing"
)

func TestRegistryLayers(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	remaining := int64(10)
	extract := func(h tar.Header, data string) error {
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		h.Size = int64(len(data))
		if e := w.WriteHeader(&h); e != nil {
			t.Fatal(e)
		}
		if _, e := w.Write([]byte(data)); e != nil {
			t.Fatal(e)
		}
		if e := w.Close(); e != nil {
			t.Fatal(e)
		}
		return unpackLayer(context.Background(), root, &buf, &remaining)
	}
	if e := extract(tar.Header{Name: "bin/tool", Mode: 0755}, "abc"); e != nil {
		t.Fatal(e)
	}
	if e := extract(tar.Header{Name: "copy", Typeflag: tar.TypeLink, Linkname: "bin/tool"}, ""); e != nil {
		t.Fatal(e)
	}
	if e := extract(tar.Header{Name: "bin/.wh.tool"}, ""); e != nil {
		t.Fatal(e)
	}
	if _, e := root.Stat("bin/tool"); !os.IsNotExist(e) {
		t.Fatal("whiteout failed")
	}
	if b, e := root.ReadFile("copy"); e != nil || string(b) != "abc" {
		t.Fatal("missing copy")
	}
	outside := t.TempDir()
	if e := extract(tar.Header{Name: "escape", Typeflag: tar.TypeSymlink, Linkname: outside}, ""); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"escape/test", "../escape", "/absolute", "bin/.wh..."} {
		if e := extract(tar.Header{Name: name}, ""); e == nil {
			t.Fatalf("allowed %s", name)
		}
	}
	if e := extract(tar.Header{Name: "large"}, "12345"); e == nil {
		t.Fatal("expansion budget ignored")
	}
}

func TestLayerHeartbeat(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "layer")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	mi := &managedInstance{status: protocol.StateCreating}
	adapter := &PocketLinuxAdapter{instances: map[string]*managedInstance{"example": mi}}
	progress := protocol.InstallProgress{Layer: 2, Layers: 4, Size: 9}
	mi.trackLayer(f, progress)
	if _, err = f.WriteString("abcd"); err != nil {
		t.Fatal(err)
	}
	before := adapter.List()[0].Installation
	if _, err = f.WriteString("efghi"); err != nil {
		t.Fatal(err)
	}
	progress.Unpacking = true
	mi.trackLayer(f, progress)
	after := adapter.List()[0].Installation
	if before == nil || before.Received != 4 || before.Unpacking || after == nil || after.Received != 9 || !after.Unpacking {
		t.Fatalf("before=%+v after=%+v", before, after)
	}
	mi.trackLayer(nil, protocol.InstallProgress{})
	if adapter.List()[0].Installation != nil {
		t.Fatal("stale layer")
	}
}
