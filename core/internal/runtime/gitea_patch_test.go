package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGiteaPatchResume(t *testing.T) {
	for _, mode := range []string{"resume", "restart", "invalid-range", "corrupt-prefix", "redirect", "oversized", "offline"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			first, e := patchCache(dir)
			if e != nil {
				t.Fatal(e)
			}
			prefix := "abc"
			if mode == "corrupt-prefix" {
				prefix = "xxx"
			}
			if mode == "offline" {
				prefix = "abcdef"
			}
			if _, e = first.WriteString(prefix); e != nil {
				t.Fatal(e)
			}
			if e = first.Close(); e != nil {
				t.Fatal(e)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/file" || mode == "offline" {
					t.Error("unexpected request")
					w.WriteHeader(404)
					return
				}
				if r.Header.Get("Range") != "bytes=3-" || r.Header.Get("Accept-Encoding") != "identity" {
					t.Error("invalid resume request")
				}
				switch mode {
				case "redirect":
					http.Redirect(w, r, "/other", 302)
					return
				case "restart":
					fmt.Fprint(w, "abcdef")
					return
				case "oversized":
					fmt.Fprint(w, "abcdefg")
					return
				case "invalid-range":
					w.Header().Set("Content-Range", "bytes 2-4/6")
				default:
					w.Header().Set("Content-Range", "bytes 3-5/6")
				}
				w.WriteHeader(206)
				fmt.Fprint(w, "def")
			}))
			defer srv.Close()
			f, e := patchCache(dir)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			ctx := context.Background()
			err := downloadLayer(ctx, giteaReader(ctx), srv.URL+"/file", registryLayer{Size: 6, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("abcdef")))}, f)
			ok := mode == "resume" || mode == "restart" || mode == "offline"
			if (err == nil) != ok {
				t.Fatalf("download status: %v", err)
			}
			if ok {
				got, e := os.ReadFile(f.Name())
				if e != nil || string(got) != "abcdef" {
					t.Fatal("wrong bytes")
				}
			}
		})
	}
}

func TestGiteaBoundedRanges(t *testing.T) {
	const data = "0123456789abcdefghijk"
	layer := registryLayer{Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))}
	for _, mode := range []string{"empty", "resume", "corrupt", "ignored", "wrong offset", "short", "oversized", "cancel", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f, err := patchCache(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			prefix := "01"
			if mode == "empty" {
				prefix = ""
			}
			if mode == "corrupt" {
				prefix = "xx"
			}
			if _, err = f.WriteString(prefix); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "ignored" {
					fmt.Fprint(w, data)
					return
				}
				var start, end int
				if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); e != nil || start < len(prefix) || end >= len(data) || start > end || end-start >= 3 || r.Header.Get("Accept-Encoding") != "identity" {
					t.Error("bad range request")
					w.WriteHeader(400)
					return
				}
				content := data[start : end+1]
				if start == 8 {
					switch mode {
					case "wrong offset":
						start++
					case "short":
						content = content[:1]
					case "oversized":
						content += "!"
					case "cancel":
						cancel()
					case "redirect":
						http.Redirect(w, r, "/other", 302)
						return
					}
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
				w.WriteHeader(206)
				fmt.Fprint(w, content)
			}))
			defer server.Close()
			err = downloadGitea(ctx, server.URL, layer, f, 3)
			ok := mode == "empty" || mode == "resume" || mode == "ignored"
			if (err == nil) != ok {
				t.Fatalf("unexpected result: %v", err)
			}
			got, e := os.ReadFile(f.Name())
			if e != nil {
				t.Fatal(e)
			}
			if ok && string(got) != data {
				t.Fatal("wrong file")
			}
			if !ok && mode != "corrupt" && mode != "cancel" && string(got) != data[:8] {
				t.Fatalf("unexpected partial file %q", got)
			}
		})
	}
}

// A slow range must not hold back the already completed prefix or leave a
// vacant download slot while other ranges are still arriving.
func TestGiteaRangeWindow(t *testing.T) {
	const data = "0123456789abcdefghijk"
	layer := registryLayer{Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))}
	f, err := patchCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	advanced := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start, end int
		if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		switch start {
		case 6:
			select {
			case <-advanced:
			case <-r.Context().Done():
				return
			case <-time.After(3 * time.Second):
				t.Error("idle slot behind slow range")
				w.WriteHeader(503)
				return
			}
		case 15:
			st, e := f.Stat()
			if e != nil || st.Size() != 6 {
				t.Error("completed prefix was not saved before refilling the window")
			}
			close(advanced)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.WriteHeader(206)
		fmt.Fprint(w, data[start:end+1])
	}))
	defer server.Close()
	if err = downloadGitea(context.Background(), server.URL, layer, f, 3); err != nil {
		t.Fatal(err)
	}
}

func TestGiteaIdleRetry(t *testing.T) {
	for _, mode := range []string{"recover", "stall", "abort"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") != "bytes=2-5" {
					t.Error("range changed")
				}
				n := attempts.Add(1)
				w.Header().Set("Content-Range", "bytes 2-5/8")
				w.WriteHeader(206)
				if mode == "recover" && n == 2 {
					fmt.Fprint(w, "abcd")
					return
				}
				fmt.Fprint(w, "ab")
				w.(http.Flusher).Flush()
				if mode == "abort" {
					cancel()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			data, err := readGiteaPartWithIdle(ctx, server.URL, 2, 5, 8, 250*time.Millisecond)
			switch mode {
			case "recover":
				if err != nil || string(data) != "abcd" || attempts.Load() != 2 {
					t.Fatal(err, string(data), attempts.Load())
				}
			case "stall":
				if err == nil || !strings.Contains(err.Error(), "stalled") || attempts.Load() != 2 {
					t.Fatal(err, attempts.Load())
				}
			case "abort":
				if err != context.Canceled || attempts.Load() != 1 {
					t.Fatal(err, attempts.Load())
				}
			}
		})
	}
}
