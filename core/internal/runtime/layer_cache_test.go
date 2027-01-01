package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

func cacheFixture(t *testing.T, data string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), ".layer-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if _, err = f.WriteString(data); err != nil {
		t.Fatal(err)
	}
	return f
}

func cacheLayer(data string) registryLayer {
	return registryLayer{Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))}
}

func TestLayerCache(t *testing.T) {
	for _, tc := range []struct {
		name, prefix string
		offset       int64
		fail         bool
	}{
		{"partial", "abc", 3, false}, {"complete", "abcdef", -1, false}, {"corrupt", "abcxxx", 0, false},
		{"badPrefix", "xyz", 3, true}, {"empty", "", 0, false}, {"expired", "abc", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := cacheLayer("abcdef")
			cache := t.TempDir()
			prev := cacheFixture(t, tc.prefix)
			if tc.name == "expired" {
				old := time.Now().Add(-25 * time.Hour)
				if err := os.Chtimes(prev.Name(), old, old); err != nil {
					t.Fatal(err)
				}
			}
			saveLayer(cache, l, prev.Name(), 10)
			f := cacheFixture(t, "")
			if err := seedLayer(cache, l, f); err != nil {
				t.Fatal(err)
			}
			var calls int
			get := func(_ string, offset int64) (*http.Response, error) {
				calls++
				if offset != tc.offset {
					t.Fatalf("unexpected request offset %d", offset)
				}
				r := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("abcdef"[offset:]))}
				if offset > 0 {
					r.StatusCode = 206
					r.Header.Set("Content-Range", "bytes 3-5/6")
				}
				return r, nil
			}
			err := downloadLayer(context.Background(), get, "fixture", l, f)
			if (err != nil) != tc.fail || (calls == 0) != (tc.offset == -1) {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if !tc.fail {
				if b, e := os.ReadFile(f.Name()); e != nil || string(b) != "abcdef" {
					t.Fatal("wrong layer")
				}
			}
		})
	}
}

func TestLayerCacheBudget(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"abc", "def", "ghi"} {
		saveLayer(dir, cacheLayer(s), cacheFixture(t, s).Name(), 5)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != layerKey(cacheLayer("ghi").Digest) {
		t.Fatal(files, err)
	}
	if layerKey("sha256:../file") != "" || layerKey("sha256:"+strings.Repeat("/", 64)) != "" {
		t.Fatal("invalid digest accepted")
	}
	l := cacheLayer("secret")
	src := cacheFixture(t, "secret")
	if err := os.Symlink(src.Name(), filepath.Join(dir, layerKey(l.Digest))); err != nil {
		t.Fatal(err)
	}
	if f := cachedPrefix(dir, l); f != nil {
		f.Close()
		t.Fatal("followed symlink")
	}
}

func TestLayerReinstall(t *testing.T) {
	var data bytes.Buffer
	gzipWriter := gzip.NewWriter(&data)
	archive := tar.NewWriter(gzipWriter)
	contents := "restored service"
	if err := archive.WriteHeader(&tar.Header{Name: "etc/test", Mode: 0600, Size: int64(len(contents))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(archive, contents); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	l := cacheLayer(data.String())
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache", "layers")
	calls := 0
	get := func(_ string, offset int64) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data.Bytes()[:17]))}, nil
		case 2:
			return nil, io.ErrUnexpectedEOF
		case 3:
			if offset != 17 {
				t.Fatalf("expected 17 cached bytes, got %d", offset)
			}
			return &http.Response{StatusCode: 206, Header: http.Header{"Content-Range": {fmt.Sprintf("bytes 17-%d/%d", l.Size-1, l.Size)}}, Body: io.NopCloser(bytes.NewReader(data.Bytes()[17:]))}, nil
		default:
			t.Fatal("verified layer unnecessarily fetched again")
			return nil, nil
		}
	}
	for i := 0; i < 3; i++ {
		dest := filepath.Join(dir, "instances", fmt.Sprint(i), "rootfs")
		if err := os.MkdirAll(dest, 0700); err != nil {
			t.Fatal(err)
		}
		mi := &managedInstance{status: protocol.StateCreating}
		err := installLayers(context.Background(), []registryLayer{l}, "fixture", dest, cache, get, mi.trackLayer)
		if mi.installation() != nil {
			t.Fatal("stale progress")
		}
		b, readErr := os.ReadFile(filepath.Join(dest, "etc/test"))
		if i == 0 {
			if err == nil || !os.IsNotExist(readErr) {
				t.Fatal("partial layer was unpacked")
			}
		} else if err != nil || readErr != nil || string(b) != contents {
			t.Fatal(err, readErr)
		}
		if err := os.RemoveAll(filepath.Dir(dest)); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}

func TestPreferredLayers(t *testing.T) {
	layers := []registryLayer{{Digest: "small", Size: 30}, {Digest: "middle", Size: 60}, {Digest: "big", Size: 417}, {Digest: "big", Size: 417}, {Digest: "extra", Size: 39}, {Digest: "oversize", Size: 700}}
	keep := preferredLayers(layers, 512)
	if !keep["big"] || !keep["middle"] || !keep["small"] || len(keep) != 3 || layers[0].Digest != "small" {
		t.Fatal(keep, layers)
	}
	t.Log("Largest fitting layers retained within budget. Duplicate counted once. Unpack order intact.")
}
