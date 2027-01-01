package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegistryRefresh(t *testing.T) {
	for _, deny := range []bool{false, true} {
		t.Run(fmt.Sprintf("deny=%t", deny), func(t *testing.T) {
			tokens, requests := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				header := r.Header.Get("Authorization")
				if r.URL.Path == "/token" {
					if header != "" {
						t.Error("sent old bearer during refresh")
					}
					tokens++
					fmt.Fprintf(w, `{"token":"test%d"}`, tokens)
					return
				}
				requests++
				if header != fmt.Sprintf("Bearer test%d", tokens) {
					t.Error("missing or stale bearer")
				}
				if requests > 1 && (tokens < 2 || deny) {
					w.WriteHeader(401)
					return
				}
				w.WriteHeader(200)
			}))
			defer srv.Close()
			get := registryReader(context.Background(), srv.Client(), srv.URL+"/token", "fixture")
			body, err := get(srv.URL+"/manifest", 0)
			if err != nil {
				t.Fatal(err)
			}
			body.Body.Close()
			body, err = get(srv.URL+"/layer", 0)
			if body != nil {
				body.Body.Close()
			}
			if (err != nil) != deny || tokens != 2 || requests != 3 {
				t.Fatalf("tokens=%d requests=%d error=%v", tokens, requests, err)
			}
		})
	}
}

func TestRegistryTransientFailure(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"token":"fixture"}`)
			return
		}
		requests++
		if requests == 1 {
			w.WriteHeader(503)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("missing authorization on retry")
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	get := registryReader(context.Background(), srv.Client(), srv.URL+"/token", "fixture")
	body, err := get(srv.URL+"/layer", 0)
	if err != nil {
		t.Fatal(err)
	}
	body.Body.Close()
	if requests != 2 {
		t.Fatal(requests)
	}
}

func TestLayerResume(t *testing.T) {
	for _, mode := range []string{"resume", "restart", "invalid", "corrupt", "short"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					fmt.Fprint(w, `{"token":"fixture"}`)
					return
				}
				calls++
				if calls == 1 || mode == "short" {
					w.Header().Set("Content-Length", "6")
					fmt.Fprint(w, "abc")
					return
				}
				if r.Header.Get("Range") != "bytes=3-" {
					t.Error("wrong resume offset")
				}
				if mode == "restart" {
					fmt.Fprint(w, "abcdef")
					return
				}
				w.Header().Set("Content-Range", "bytes 3-5/6")
				if mode == "invalid" {
					w.Header().Set("Content-Range", "bytes 2-4/6")
				}
				w.WriteHeader(206)
				if mode == "corrupt" {
					fmt.Fprint(w, "xyz")
					return
				}
				fmt.Fprint(w, "def")
			}))
			defer srv.Close()
			f, err := os.CreateTemp(t.TempDir(), "layer")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			ctx := context.Background()
			l := registryLayer{Size: 6, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("abcdef")))}
			err = downloadLayer(ctx, registryReader(ctx, srv.Client(), srv.URL+"/token", "fixture"), srv.URL+"/blob", l, f)
			success := mode == "resume" || mode == "restart"
			if (err == nil) != success || calls > 3 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if success {
				b, e := os.ReadFile(f.Name())
				if e != nil || string(b) != "abcdef" {
					t.Fatal("incorrect layer")
				}
			}
		})
	}
}

func TestRegistryIdleResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"token":"example"}`)
			return
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Length", "6")
			fmt.Fprint(w, "abc")
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-ctx.Done():
			}
			return
		}
		if r.Header.Get("Range") != "bytes=3-" {
			t.Error("wrong resume offset")
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, "def")
	}))
	defer server.Close()
	f, err := os.CreateTemp(t.TempDir(), "layer")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l := registryLayer{Size: 6, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("abcdef")))}
	get := registryWithIdleLimit(ctx, server.Client(), server.URL+"/token", "fixture", 350*time.Millisecond)
	if err = downloadLayer(ctx, get, server.URL+"/blob", l, f); err != nil || calls.Load() != 2 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
	t.Log("Interrupted layer resumed at byte 3 and passed SHA-256.")
}

func TestRegistryRateLimit(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for header, want := range map[string]int{"": 30, "bad": 30, "0": 1, "45": 45, now.Add(time.Minute).Format(http.TimeFormat): 60} {
		d, e := registryDelay(header, now, 30*time.Second)
		if e != nil || d != time.Duration(want)*time.Second {
			t.Fatalf("delay %q: %v %v", header, d, e)
		}
	}
	for _, header := range []string{"601", "999999999999999999999999", now.Add(time.Hour).Format(http.TimeFormat)} {
		if _, e := registryDelay(header, now, time.Second); e == nil {
			t.Fatal("oversized delay accepted")
		}
	}
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"token":"test"}`)
			return
		}
		if r.Header.Get("Range") != "bytes=512-" || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("request lost its range or authorization")
		}
		if count.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(206)
	}))
	defer srv.Close()
	start := time.Now()
	var pauses []time.Duration
	res, e := registryWithPause(t.Context(), srv.Client(), srv.URL+"/token", "fixture", time.Minute, func(d time.Duration) { pauses = append(pauses, d) })(srv.URL+"/blob", 512)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if len(pauses) != 2 || pauses[0] != time.Second || pauses[1] != 0 {
		t.Fatal("missing pause or resume notification")
	}
	if count.Load() != 2 || time.Since(start) < time.Second {
		t.Fatal("registry pause ignored")
	}
}

func TestRegistryThrottleCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	_, err := registryReader(ctx, srv.Client(), srv.URL+"/token", "fixture")(srv.URL+"/manifest", 0)
	if err != context.DeadlineExceeded || calls.Load() != 1 {
		t.Fatal("cancelled delay retried", err)
	}
}
