package vault

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIncrementalRecovery(t *testing.T) {
	pub, key, e := Kit()
	if e != nil {
		t.Fatal(e)
	}
	pass := "sample test password for recovery"
	dir := t.TempDir()
	r, e := Init(dir, pass, pub, 3, 24)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	src := make([]byte, blockSize+12)
	for i := 1; i <= 3; i++ {
		src[blockSize] = byte(i)
		if e = r.Capture(ctx, bytes.NewReader(src)); e != nil {
			t.Fatal(e)
		}
		if i == 2 && r.Points[0].Added >= r.Points[1].Added {
			t.Fatal("no reuse")
		}
	}
	r, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	for i, p := range r.Points {
		src[blockSize] = byte(3 - i)
		var out bytes.Buffer
		cred := key
		if i == 1 {
			cred = pass
		}
		if e = r.Restore(ctx, p.At, cred, i != 1, &out); e != nil || !bytes.Equal(src, out.Bytes()) {
			t.Fatalf("point %d: %v", i, e)
		}
	}
	p := r.Points[0]
	if r.Restore(ctx, p.At, "bad", true, &bytes.Buffer{}) == nil {
		t.Fatal("bad kit")
	}
	file := filepath.Join(dir, p.Blocks[0].Stored)
	if e = os.WriteFile(file, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if r.Restore(ctx, p.At, key, true, &bytes.Buffer{}) == nil {
		t.Fatal("accepted corrupt block")
	}
	os.Remove(file)
	if r.Restore(ctx, p.At, key, true, &bytes.Buffer{}) == nil {
		t.Fatal("accepted missing block")
	}
}
