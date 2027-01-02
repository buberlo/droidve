package controller

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/imagestore"
	"github.com/buberlo/droidve/internal/protocol"
)

const (
	imageDownloadAttempts = 3
	imageDownloadIdle     = 90 * time.Second
	maxImageBytes         = 512 << 20
)

type imageDownloadSpec struct {
	Filename string
	URL      string
	SHA256   string
	Size     int64
}

// ImageDownloadProgress is the controller-side fetch of a missing catalogue image.
type ImageDownloadProgress struct {
	Filename string `json:"filename"`
	Received int64  `json:"received"`
	Size     int64  `json:"size"`
	Stage    string `json:"stage"`
	Error    string `json:"error,omitempty"`
}

type imageFetchState struct {
	mu       sync.Mutex
	progress ImageDownloadProgress
	partial  string
	wait     chan struct{}
	err      error
	running  bool
}

func (s *Server) initImageFetch() {
	if s.imageFetches == nil {
		s.imageFetches = make(map[string]*imageFetchState)
	}
	if s.imageClient == nil {
		s.imageClient = newImageDownloadClient()
	}
}

func newImageDownloadClient() *http.Client {
	return &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       90 * time.Second,
		},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) > 5 || next.URL.Scheme != "https" {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func (s *Server) handleImageDownloads(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"downloads": s.imageDownloadSnapshot()})
}

func (s *Server) imageDownloadSnapshot() []ImageDownloadProgress {
	s.initImageFetch()
	s.imageFetchMu.Lock()
	defer s.imageFetchMu.Unlock()
	out := make([]ImageDownloadProgress, 0, len(s.imageFetches))
	for _, st := range s.imageFetches {
		st.mu.Lock()
		p := st.progress
		if st.partial != "" {
			if info, err := os.Stat(st.partial); err == nil {
				p.Received = info.Size()
			}
		}
		st.mu.Unlock()
		if p.Filename != "" && (p.Stage == "downloading" || p.Stage == "verifying" || p.Error != "") {
			out = append(out, p)
		}
	}
	return out
}

func controllerImageFilename(rootfs string) (string, bool) {
	raw := strings.TrimSpace(rootfs)
	if !strings.HasPrefix(raw, "controller://") {
		return "", false
	}
	rel := strings.TrimLeft(strings.TrimPrefix(raw, "controller://"), "/")
	if !strings.HasPrefix(rel, "api/v1/images/") {
		return "", false
	}
	return sanitizeImageFilename(strings.TrimPrefix(rel, "api/v1/images/"))
}

func (s *Server) ensureControllerImage(ctx context.Context, filename string) error {
	filename, ok := sanitizeImageFilename(filename)
	if !ok {
		return fmt.Errorf("invalid image filename")
	}
	if path, info, found := s.locateImage(filename); found {
		return s.verifyLocalImage(path, info, filename)
	}
	spec, err := s.lookupImageDownload(filename)
	if err != nil {
		return err
	}
	return s.fetchImage(ctx, spec)
}

func (s *Server) lookupImageDownload(filename string) (imageDownloadSpec, error) {
	var found imageDownloadSpec
	for _, app := range s.appliances() {
		local := protocol.ResolveImageURL(app.Image.Local, app.Runtime.Arch)
		if local == "" {
			if name, ok := controllerImageFilename(protocol.ResolveImageURL(app.Image.URL, app.Runtime.Arch)); ok {
				local = name
			}
		}
		if local != filename {
			continue
		}
		download := strings.TrimSpace(protocol.ResolveImageURL(app.Image.Download, app.Runtime.Arch))
		digest := strings.ToLower(strings.TrimSpace(app.Image.SHA256))
		if download == "" {
			continue
		}
		found = imageDownloadSpec{Filename: filename, URL: download, SHA256: digest, Size: app.Image.Size}
		break
	}
	if signed, pub, ok := s.signedServiceImage(filename); ok {
		if found.SHA256 != "" && found.SHA256 != signed.Digest {
			return imageDownloadSpec{}, fmt.Errorf("catalogue SHA-256 for %s does not match the signed image store", filename)
		}
		found.Filename = filename
		found.SHA256 = signed.Digest
		found.Size = signed.Size
		if found.URL == "" {
			return imageDownloadSpec{}, fmt.Errorf("image %q is missing locally and the catalogue has no download URL", filename)
		}
		if !signed.Valid(pub) {
			return imageDownloadSpec{}, fmt.Errorf("signed image store entry for %s is invalid", filename)
		}
	}
	if found.URL == "" {
		return imageDownloadSpec{}, fmt.Errorf("image %q not found in appliance directory %q; build it with ./scripts/build_appliances.sh and place the tarball in the controller's --appliance-dir", filename, s.applianceDir)
	}
	if found.SHA256 == "" || len(found.SHA256) != 64 {
		return imageDownloadSpec{}, fmt.Errorf("catalogue entry for %s is missing a SHA-256 digest", filename)
	}
	if _, err := hex.DecodeString(found.SHA256); err != nil {
		return imageDownloadSpec{}, fmt.Errorf("catalogue entry for %s has an invalid SHA-256 digest", filename)
	}
	parsed, err := url.Parse(found.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return imageDownloadSpec{}, fmt.Errorf("catalogue download URL for %s must be HTTPS", filename)
	}
	if s.imageURLOverride != nil {
		if override := s.imageURLOverride(filename, found.URL); override != "" {
			found.URL = override
			parsed, err = url.Parse(found.URL)
			if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
				return imageDownloadSpec{}, fmt.Errorf("test download URL for %s is invalid", filename)
			}
		}
	}
	return found, nil
}

func (s *Server) signedServiceImage(filename string) (imagestore.Image, ed25519.PublicKey, bool) {
	images, pub, err := s.trustedImageCatalog()
	if err != nil {
		return imagestore.Image{}, nil, false
	}
	for _, img := range images {
		if img.Kind == "Service" && img.Name == filename {
			return img, pub, true
		}
	}
	return imagestore.Image{}, pub, false
}

func (s *Server) trustedImageCatalog() ([]imagestore.Image, ed25519.PublicKey, error) {
	if s.imageTrust != nil {
		return s.imageTrust, s.imagePub, nil
	}
	key, err := hex.DecodeString(strings.TrimSpace(imageKey))
	if err != nil {
		return nil, nil, err
	}
	images, err := imagestore.Parse(signedImages, ed25519.PublicKey(key))
	return images, ed25519.PublicKey(key), err
}

func (s *Server) verifyLocalImage(path string, info os.FileInfo, filename string) error {
	signed, pub, ok := s.signedServiceImage(filename)
	if !ok {
		return nil
	}
	if info.Size() != signed.Size {
		return fmt.Errorf("local image %s has size %d, expected %d", filename, info.Size(), signed.Size)
	}
	sum, err := s.imageHashes.sha256File(path, info)
	if err != nil {
		return fmt.Errorf("failed to hash local image %s", filename)
	}
	if sum != signed.Digest {
		return fmt.Errorf("local image %s SHA-256 mismatch: expected %s got %s", filename, signed.Digest, sum)
	}
	if !signed.Valid(pub) {
		return fmt.Errorf("signed image store entry for %s is invalid", filename)
	}
	return nil
}

func (s *Server) fetchImage(ctx context.Context, spec imageDownloadSpec) error {
	s.initImageFetch()
	s.imageFetchMu.Lock()
	st, ok := s.imageFetches[spec.Filename]
	if !ok {
		st = &imageFetchState{}
		s.imageFetches[spec.Filename] = st
	}
	st.mu.Lock()
	if st.running {
		wait := st.wait
		st.mu.Unlock()
		s.imageFetchMu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wait:
			st.mu.Lock()
			err := st.err
			st.mu.Unlock()
			return err
		}
	}
	st.running = true
	st.wait = make(chan struct{})
	st.err = nil
	st.progress = ImageDownloadProgress{Filename: spec.Filename, Size: spec.Size, Stage: "downloading"}
	st.mu.Unlock()
	s.imageFetchMu.Unlock()

	err := s.downloadAndStore(ctx, spec, st)

	st.mu.Lock()
	st.running = false
	st.err = err
	if err != nil {
		st.progress.Stage = "error"
		st.progress.Error = err.Error()
	} else {
		st.progress.Stage = "ready"
		st.progress.Received = spec.Size
		st.progress.Error = ""
	}
	close(st.wait)
	st.mu.Unlock()
	return err
}

func (s *Server) downloadAndStore(ctx context.Context, spec imageDownloadSpec, st *imageFetchState) error {
	if err := os.MkdirAll(s.applianceDir, 0o755); err != nil {
		return fmt.Errorf("create appliance directory: %w", err)
	}
	tmpDir := filepath.Join(s.cfg.DataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return fmt.Errorf("create controller tmp dir: %w", err)
	}
	partial := filepath.Join(tmpDir, spec.Filename+".partial")
	st.mu.Lock()
	st.partial = partial
	st.mu.Unlock()

	var last error
	for attempt := 1; attempt <= imageDownloadAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		last = s.downloadOnce(ctx, spec, partial)
		if last == nil {
			break
		}
		if errors.Is(last, errImageDigest) || errors.Is(last, errImageSignature) {
			_ = os.Remove(partial)
			return last
		}
		if attempt < imageDownloadAttempts && retryableDownload(last) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
			continue
		}
		return last
	}
	if last != nil {
		return last
	}

	st.mu.Lock()
	st.progress.Stage = "verifying"
	st.mu.Unlock()

	if err := s.verifyDownloadedImage(partial, spec); err != nil {
		_ = os.Remove(partial)
		return err
	}
	dest := filepath.Join(s.applianceDir, spec.Filename)
	if err := os.Rename(partial, dest); err != nil {
		return fmt.Errorf("store image %s: %w", spec.Filename, err)
	}
	s.imageHashes.mu.Lock()
	delete(s.imageHashes.entries, dest)
	s.imageHashes.mu.Unlock()
	return nil
}

var (
	errImageDigest    = errors.New("image SHA-256 mismatch")
	errImageSignature = errors.New("image signature mismatch")
)

func (s *Server) verifyDownloadedImage(path string, spec imageDownloadSpec) error {
	size, digest, err := imagestore.Hash(path)
	if err != nil {
		return fmt.Errorf("hash downloaded image %s: %w", spec.Filename, err)
	}
	if spec.Size > 0 && size != spec.Size {
		return fmt.Errorf("%w for %s: expected %d bytes got %d", errImageDigest, spec.Filename, spec.Size, size)
	}
	if digest != spec.SHA256 {
		return fmt.Errorf("%w for %s: expected %s got %s", errImageDigest, spec.Filename, spec.SHA256, digest)
	}
	if signed, pub, ok := s.signedServiceImage(spec.Filename); ok {
		if signed.Digest != digest || signed.Size != size || !signed.Valid(pub) {
			return fmt.Errorf("%w for %s", errImageSignature, spec.Filename)
		}
	}
	return nil
}

func (s *Server) downloadOnce(ctx context.Context, spec imageDownloadSpec, partial string) error {
	if err := os.MkdirAll(filepath.Dir(partial), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open partial image %s: %w", spec.Filename, err)
	}
	defer f.Close()

	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if spec.Size > 0 && offset > spec.Size {
		if err := f.Truncate(0); err != nil {
			return err
		}
		offset = 0
	}
	if spec.Size > 0 && offset == spec.Size {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, nil)
	if err != nil {
		return err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := s.imageClient.Do(req)
	if err != nil {
		return classifyDownloadError(spec.Filename, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		if offset > 0 {
			if err := f.Truncate(0); err != nil {
				return err
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return err
			}
			offset = 0
		}
	case http.StatusPartialContent:
		wantPrefix := fmt.Sprintf("bytes %d-", offset)
		if offset == 0 || !strings.HasPrefix(resp.Header.Get("Content-Range"), wantPrefix) {
			return fmt.Errorf("invalid resume response for %s", spec.Filename)
		}
	case http.StatusRequestedRangeNotSatisfiable:
		if err := f.Truncate(0); err != nil {
			return err
		}
		return fmt.Errorf("download resume for %s was rejected; retry the transfer", spec.Filename)
	default:
		return fmt.Errorf("download %s failed (HTTP %d)", spec.Filename, resp.StatusCode)
	}

	limit := int64(maxImageBytes)
	if spec.Size > 0 {
		limit = spec.Size - offset
	}
	written, err := copyWithIdle(ctx, f, resp.Body, limit+1, imageDownloadIdle)
	if err != nil {
		return classifyDownloadError(spec.Filename, err)
	}
	if spec.Size > 0 && offset+written != spec.Size {
		return fmt.Errorf("incomplete download of %s: got %d of %d bytes", spec.Filename, offset+written, spec.Size)
	}
	if written > limit {
		_ = f.Truncate(0)
		return fmt.Errorf("download of %s exceeded the expected size", spec.Filename)
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return nil
}

func copyWithIdle(ctx context.Context, dst io.Writer, src io.Reader, limit int64, idle time.Duration) (int64, error) {
	buf := make([]byte, 64*1024)
	var written int64
	timer := time.NewTimer(idle)
	defer timer.Stop()
	for written < limit {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(idle)
		type result struct {
			n   int
			err error
		}
		ch := make(chan result, 1)
		go func() {
			n, err := src.Read(buf)
			ch <- result{n, err}
		}()
		select {
		case <-ctx.Done():
			return written, ctx.Err()
		case <-timer.C:
			return written, fmt.Errorf("download stalled")
		case res := <-ch:
			if res.n > 0 {
				n, err := dst.Write(buf[:res.n])
				written += int64(n)
				if err != nil {
					return written, err
				}
			}
			if res.err == io.EOF {
				return written, nil
			}
			if res.err != nil {
				return written, res.err
			}
		}
	}
	return written, nil
}

func retryableDownload(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errImageDigest) || errors.Is(err, errImageSignature) || errors.Is(err, context.Canceled) {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "offline") || strings.Contains(msg, "stalled") ||
		strings.Contains(msg, "incomplete") || strings.Contains(msg, "unreachable") ||
		strings.Contains(msg, "timeout") || strings.Contains(msg, "HTTP 5") ||
		strings.Contains(msg, "resume") || strings.Contains(msg, "unexpected EOF") ||
		strings.Contains(msg, "connection reset")
}

func classifyDownloadError(filename string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var netErr net.Error
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) || errors.As(err, &netErr) || isOfflineError(err) {
		return fmt.Errorf("Cannot download %s: the device is offline or the release host is unreachable. Connect to the network and retry", filename)
	}
	return fmt.Errorf("download %s: %w", filename, err)
}

func isOfflineError(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{"no such host", "network is unreachable", "connection refused", "connection reset", "i/o timeout", "temporary failure", "offline", "no route to host"} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func (s *Server) ensureRootfsImage(ctx context.Context, rootfs string) error {
	filename, ok := controllerImageFilename(rootfs)
	if !ok {
		return nil
	}
	if err := s.ensureControllerImage(ctx, filename); err != nil {
		if _, _, found := s.locateImage(filename); found {
			return err
		}
		if _, lookupErr := s.lookupImageDownload(filename); lookupErr != nil && strings.Contains(lookupErr.Error(), "not found in appliance directory") {
			return lookupErr
		}
		return err
	}
	return nil
}
