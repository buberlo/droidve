package runtime

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/klauspost/compress/zstd"
)

// Registry references come from the compiled catalogue. Fetch the ARM64
// manifest by digest and validate each compressed layer before unpacking.
// Never run container entrypoints, hooks or commands from registry metadata.
type layerTracker func(*os.File, protocol.InstallProgress)

type registryLayer struct {
	Digest    string
	Size      int64
	MediaType string
}

func installOCI(ctx context.Context, p protocol.ServicePackage, dest, cache string, track layerTracker) error {
	host, repo, ok := strings.Cut(p.Registry, "/")
	if !ok || repo == "" {
		return fmt.Errorf("invalid repository")
	}
	auth := "https://auth.docker.io/token?service=registry.docker.io"
	if host == "ghcr.io" {
		auth = "https://ghcr.io/token?service=ghcr.io"
	} else if host != "registry-1.docker.io" {
		return fmt.Errorf("unsupported registry")
	}
	client := http.Client{Timeout: 30 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 6 || r.URL.Scheme != "https" {
			return fmt.Errorf("invalid layer redirect")
		}
		if r.URL.Host != host {
			r.Header.Del("Authorization")
		}
		return nil
	}}
	// Large ARM64 packages can take longer than a registry bearer lifetime.
	ctx, cancel := context.WithTimeout(ctx, 55*time.Minute)
	defer cancel()
	// Registry requests and layer reads are sequential. Restore the exact
	// current layer after a throttle pause, including any downloaded prefix.
	var active *os.File
	var progress protocol.InstallProgress
	report := func(file *os.File, p protocol.InstallProgress) {
		active, progress = file, p
		track(file, p)
	}
	pause := func(delay time.Duration) {
		if delay == 0 {
			track(active, progress)
			return
		}
		track(nil, protocol.InstallProgress{Stage: fmt.Sprintf("Registry download limit reached. Retrying after %s", delay.Round(time.Second))})
	}
	get := registryWithPause(ctx, &client, auth+"&scope=repository:"+repo+":pull", host, 90*time.Second, pause)
	base := "https://" + host + "/v2/" + repo
	r, e := get(base+"/manifests/sha256:"+p.SHA256, 0)
	if e != nil {
		return e
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	r.Body.Close()
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != p.SHA256 {
		return fmt.Errorf("invalid manifest digest")
	}
	var manifest struct{ Layers []registryLayer }
	if json.Unmarshal(raw, &manifest) != nil || len(manifest.Layers) == 0 {
		return fmt.Errorf("empty manifest")
	}
	return installLayers(ctx, manifest.Layers, base, dest, cache, get, report)
}

func installLayers(ctx context.Context, layers []registryLayer, base, dest, cache string, get registryGet, track layerTracker) error {
	root, e := os.OpenRoot(dest)
	if e != nil {
		return e
	}
	defer root.Close()
	remaining := int64(8 << 30)
	keep := preferredLayers(layers, layerBudget)
	for n, l := range layers {
		if l.Size <= 0 || l.Size > 3<<30 || layerKey(l.Digest) == "" {
			return fmt.Errorf("invalid layer")
		}
		err := func() error {
			f, e := os.CreateTemp(path.Dir(dest), ".layer-*")
			if e != nil {
				return e
			}
			defer os.Remove(f.Name())
			defer f.Close()
			if err := seedLayer(cache, l, f); err != nil {
				return err
			}
			progress := protocol.InstallProgress{Layer: n + 1, Layers: len(layers), Size: l.Size}
			track(f, progress)
			defer track(nil, protocol.InstallProgress{})
			if err := downloadLayer(ctx, get, base+"/blobs/"+l.Digest, l, f); err != nil {
				if st, e := f.Stat(); e == nil && st.Size() < l.Size {
					saveLayer(cache, l, f.Name(), layerBudget)
				}
				return err
			}
			if keep[l.Digest] {
				saveLayer(cache, l, f.Name(), layerBudget)
			}
			if _, e = f.Seek(0, 0); e != nil {
				return e
			}
			progress.Unpacking = true
			track(f, progress)
			if strings.HasSuffix(l.MediaType, "zstd") {
				z, e := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(128<<20))
				if e != nil {
					return e
				}
				defer z.Close()
				return unpackLayer(ctx, root, z, &remaining)
			}
			z, e := gzip.NewReader(f)
			if e != nil {
				return e
			}
			defer z.Close()
			return unpackLayer(ctx, root, z, &remaining)
		}()
		if err != nil {
			return fmt.Errorf("layer %d of %d: %w", n+1, len(layers), err)
		}
	}
	return nil
}

func unpackLayer(ctx context.Context, root *os.Root, src io.Reader, remaining *int64) error {
	tr := tar.NewReader(src)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name := path.Clean(h.Name)
		if name == "." {
			continue
		}
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || name == ".." {
			return fmt.Errorf("invalid image path")
		}
		parent, file := path.Split(name)
		if parent != "" {
			if e = root.MkdirAll(parent, 0755); e != nil {
				return e
			}
		}
		if strings.HasPrefix(file, ".wh.") {
			target := strings.TrimPrefix(file, ".wh.")
			if target == ".wh..opq" {
				return fmt.Errorf("opaque directory unsupported: %s", parent)
			}
			if target == "" || target == "." || target == ".." {
				return fmt.Errorf("invalid whiteout")
			}
			if e = root.RemoveAll(parent + target); e != nil {
				return e
			}
			continue
		}
		if h.Typeflag == tar.TypeDir {
			if e = root.MkdirAll(name, 0755); e != nil {
				return e
			}
			continue
		}
		if e = root.Remove(name); e != nil && !os.IsNotExist(e) {
			return e
		}
		switch h.Typeflag {
		case tar.TypeSymlink:
			e = root.Symlink(h.Linkname, name)
		case tar.TypeReg, tar.TypeLink:
			var source io.Reader = tr
			size, mode := h.Size, h.FileInfo().Mode().Perm()
			var link *os.File
			if h.Typeflag == tar.TypeLink {
				link, e = root.Open(h.Linkname)
				if e != nil {
					return e
				}
				info, err := link.Stat()
				if err != nil || !info.Mode().IsRegular() {
					link.Close()
					return fmt.Errorf("invalid hard link")
				}
				source, size, mode = link, info.Size(), info.Mode().Perm()
			}
			*remaining -= size
			if *remaining < 0 {
				if link != nil {
					link.Close()
				}
				return fmt.Errorf("image exceeds expansion limit")
			}
			var out *os.File
			out, e = root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0600)
			if e == nil {
				_, e = io.CopyN(out, source, size)
				closeErr := out.Close()
				if e == nil {
					e = closeErr
				}
			}
			if link != nil {
				link.Close()
			}
		default:
			return fmt.Errorf("unsupported layer entry %s", name)
		}
		if e != nil {
			return e
		}
	}
}

// One reader is used sequentially for one installation. Refresh only once
// per request and never send a previous bearer to the token endpoint.
type registryGet func(string, int64) (*http.Response, error)

// Rehash any cached prefix before resuming. Never unpack unverified bytes.
func downloadLayer(ctx context.Context, get registryGet, url string, l registryLayer, f *os.File) error {
	digest := sha256.New()
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	offset, err := io.Copy(digest, io.LimitReader(f, l.Size+1))
	if err != nil {
		return err
	}
	if offset >= l.Size {
		if offset == l.Size && fmt.Sprintf("sha256:%x", digest.Sum(nil)) == l.Digest {
			return nil
		}
		if err = f.Truncate(0); err != nil {
			return err
		}
		if _, err = f.Seek(0, 0); err != nil {
			return err
		}
		digest.Reset()
		offset = 0
	}
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		r, err := get(url, offset)
		if err != nil {
			return err
		}
		if r.StatusCode == http.StatusPartialContent {
			if offset == 0 || r.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, l.Size-1, l.Size) {
				r.Body.Close()
				return fmt.Errorf("invalid layer range")
			}
		} else if offset != 0 {
			// Some registries ignore Range. Replace the incomplete file in that case.
			if err = f.Truncate(0); err != nil {
				r.Body.Close()
				return err
			}
			if _, err = f.Seek(0, 0); err != nil {
				r.Body.Close()
				return err
			}
			digest.Reset()
			offset = 0
		}
		n, err := io.Copy(io.MultiWriter(f, digest), io.LimitReader(r.Body, l.Size-offset+1))
		r.Body.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		offset += n
		if offset > l.Size {
			return fmt.Errorf("oversized layer")
		}
		if offset == l.Size {
			if err != nil {
				return fmt.Errorf("layer transfer failed")
			}
			if fmt.Sprintf("sha256:%x", digest.Sum(nil)) != l.Digest {
				return fmt.Errorf("layer SHA-256 mismatch")
			}
			return nil
		}
		if _, failed := err.(*os.PathError); failed {
			return err
		}
	}
	return fmt.Errorf("incomplete layer: %d of %d bytes", offset, l.Size)
}

// Reset the idle limit on each read. A stalled body must release the
// connection so downloadLayer can retry with the verified prefix.
type registryBody struct {
	io.ReadCloser
	timer  *time.Timer
	cancel context.CancelFunc
	idle   time.Duration
}

func (b *registryBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if n > 0 {
		b.timer.Reset(b.idle)
	}
	return n, err
}

func (b *registryBody) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}

func registryReader(ctx context.Context, client *http.Client, auth, host string) registryGet {
	return registryWithIdleLimit(ctx, client, auth, host, 90*time.Second)
}

// A registry may return either a delta in seconds or an HTTP date.
// Refuse delays outside the install budget instead of retrying early.
func registryDelay(header string, now time.Time, fallback time.Duration) (time.Duration, error) {
	const budget = 10 * time.Minute
	header = strings.TrimSpace(header)
	delay := fallback
	if n, err := strconv.ParseUint(header, 10, 64); err == nil {
		if n > uint64(budget/time.Second) {
			return 0, fmt.Errorf("registry requested a long pause. Retry installation later")
		}
		delay = time.Duration(n) * time.Second
	} else if date, err := http.ParseTime(header); err == nil {
		delay = date.Sub(now)
		if delay > budget {
			return 0, fmt.Errorf("registry requested a long pause. Retry installation later")
		}
	} else if header != "" && strings.Trim(header, "0123456789") == "" {
		return 0, fmt.Errorf("registry retry delay exceeds installation budget")
	}
	return max(time.Second, delay), nil
}

func registryWithIdleLimit(ctx context.Context, client *http.Client, auth, host string, idle time.Duration) registryGet {
	return registryWithPause(ctx, client, auth, host, idle, nil)
}

func registryWithPause(ctx context.Context, client *http.Client, auth, host string, idle time.Duration, pause func(time.Duration)) registryGet {
	var token string
	request := func(url, bearer string, offset int64) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
			req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json")
		}
		// Retry only before handing any bytes to the caller. Reissue the
		// original URL so each attempt obtains fresh signed redirects.
		for attempt := 0; ; attempt++ {
			attemptCtx, cancel := context.WithCancel(ctx)
			timer := time.AfterFunc(idle, cancel)
			resp, err := client.Do(req.Clone(attemptCtx))
			if err != nil {
				timer.Stop()
				cancel()
			} else {
				timer.Reset(idle)
				resp.Body = &registryBody{ReadCloser: resp.Body, timer: timer, cancel: cancel, idle: idle}
			}
			delay := time.Second << attempt
			if err == nil {
				switch resp.StatusCode {
				case http.StatusTooManyRequests:
					resp.Body.Close()
					if attempt >= 4 {
						return nil, fmt.Errorf("%s is rate limiting downloads (429). Retry installation later", host)
					}
					delay, err = registryDelay(resp.Header.Get("Retry-After"), time.Now(), 30*time.Second<<attempt)
					if err != nil {
						return nil, err
					}
					if pause != nil {
						pause(delay)
					}
					select {
					case <-ctx.Done():
						if pause != nil {
							pause(0)
						}
						return nil, ctx.Err()
					case <-time.After(delay):
						if pause != nil {
							pause(0)
						}
					}
					continue
				case 408, 502, 503, 504:
					if attempt >= 2 {
						return resp, nil
					}
					resp.Body.Close()
				default:
					return resp, nil
				}
			} else if ctx.Err() != nil {
				return nil, ctx.Err()
			} else if resp != nil || attempt >= 2 {
				return nil, fmt.Errorf("cannot reach %s registry", host)
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	return func(url string, offset int64) (*http.Response, error) {
		for attempt := 0; attempt < 2; attempt++ {
			if token == "" {
				r, err := request(auth, "", 0)
				if err != nil {
					return nil, err
				}
				var a struct{ Token string }
				err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&a)
				r.Body.Close()
				if err != nil || r.StatusCode != http.StatusOK || a.Token == "" {
					return nil, fmt.Errorf("registry authentication failed")
				}
				token = a.Token
			}
			r, err := request(url, token, offset)
			if err != nil {
				return nil, err
			}
			if r.StatusCode == http.StatusOK || (offset > 0 && r.StatusCode == http.StatusPartialContent) {
				return r, nil
			}
			r.Body.Close()
			if r.StatusCode != http.StatusUnauthorized {
				return nil, fmt.Errorf("%s returned %d for package", host, r.StatusCode)
			}
			token = ""
		}
		return nil, fmt.Errorf("registry refused refreshed access")
	}
}
