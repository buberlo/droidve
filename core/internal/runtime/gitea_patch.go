package runtime

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/vault"
)

// Only the exact ARM64 pair covered by TestGiteaBinaryRecovery is supported.
// A dashboard request never specifies a URL, executable path or target digest.
const (
	giteaPath   = "opt/gitea/gitea"
	giteaBase   = "655a79014575517c844f8f95208d645908addea8b1cfd679606ee898ca943477"
	giteaTarget = "2808f758d4a22cb7e325cca98b3f2e995dcc2b6f727110b3105a3c8dadf0fdd7"
	giteaBytes  = 109847552
	giteaPair   = "gitea-arm64:" + giteaBase + ":" + giteaTarget
)

type binaryStatus struct {
	CachedBytes, TotalBytes                int64
	Installed, Target, Revision, RestoreAt string
	Stopped, Configured                    bool
}

func giteaDigest(root *os.Root) string {
	info, err := root.Lstat(giteaPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 160<<20 {
		return ""
	}
	f, err := openUpdateFile(root, giteaPath, 160<<20)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, io.LimitReader(f, 160<<20)); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func giteaStatus(root *os.Root, repo *vault.Repository, stopped bool) *binaryStatus {
	s := &binaryStatus{Stopped: stopped, Configured: repo != nil}
	switch giteaDigest(root) {
	case giteaBase:
		s.Installed = "1.23.6"
		s.Target = "1.23.8"
		s.Revision = giteaPair
	case giteaTarget:
		s.Installed = "1.23.8"
		if repo != nil {
			for _, point := range repo.Points {
				if point.BeforeUpdate == giteaPair {
					s.RestoreAt = point.At.Format(time.RFC3339Nano)
					break
				}
			}
		}
	default:
		return nil
	}
	return s
}

const giteaURL = "https://dl.gitea.com/gitea/1.23.8/gitea-1.23.8-linux-arm64"

func giteaReader(ctx context.Context) registryGet {
	return giteaRangeReader(ctx, -1, 90*time.Second)
}

func giteaRangeReader(ctx context.Context, last int64, idle time.Duration) registryGet {
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(url string, offset int64) (*http.Response, error) {
		requestCtx, cancel := context.WithCancel(ctx)
		req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		if last >= offset {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, last))
		} else if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		req.Header.Set("Accept-Encoding", "identity")
		timer := time.AfterFunc(idle, cancel)
		res, err := client.Do(req)
		if err != nil {
			timer.Stop()
			cancel()
			return nil, err
		}
		res.Body = &registryBody{ReadCloser: res.Body, timer: timer, cancel: cancel, idle: idle}
		if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
			res.Body.Close()
			return nil, fmt.Errorf("Gitea download returned HTTP %d", res.StatusCode)
		}
		return res, nil
	}
}

// Request one range first, then at most four at once. Only append complete
// adjacent ranges so a crash leaves a usable prefix instead of a sparse file.
func downloadGitea(ctx context.Context, url string, layer registryLayer, file *os.File, chunk int64) error {
	offset, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if offset >= layer.Size || layer.Size-offset <= chunk {
		return downloadLayer(ctx, giteaReader(ctx), url, layer, file)
	}
	if chunk <= 0 {
		return fmt.Errorf("invalid range size")
	}
	first, err := readGiteaPart(ctx, url, offset, offset+chunk-1, layer.Size)
	if err == errRangeIgnored {
		return downloadLayer(ctx, giteaReader(ctx), url, layer, file)
	}
	if err != nil {
		return err
	}
	if _, err = file.Write(first); err != nil {
		return err
	}
	offset += int64(len(first))
	// A buffered result per slot lets cancelled jobs finish even if the
	// consumer already returned. Join them before releasing the patch cache.
	window, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	type part struct {
		data []byte
		err  error
	}
	queue := make([]chan part, 0, 4)
	for offset < layer.Size || len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		for offset < layer.Size && len(queue) < 4 {
			start := offset
			end := min(start+chunk, layer.Size) - 1
			ch := make(chan part, 1)
			queue = append(queue, ch)
			wg.Go(func() {
				data, e := readGiteaPart(window, url, start, end, layer.Size)
				ch <- part{data, e}
			})
			offset = end + 1
		}
		next := <-queue[0]
		queue[0] = nil
		queue = queue[1:]
		if next.err != nil {
			return next.err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err = file.Write(next.data); err != nil {
			return err
		}
	}
	// Check the whole file, including bytes left by a previous transfer.
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	size, err := io.Copy(h, io.LimitReader(file, layer.Size+1))
	if err != nil {
		return err
	}
	if size != layer.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != layer.Digest {
		return fmt.Errorf("Gitea SHA-256 mismatch")
	}
	return ctx.Err()
}

func readGiteaPart(ctx context.Context, url string, start, end, size int64) ([]byte, error) {
	return readGiteaPartWithIdle(ctx, url, start, end, size, 90*time.Second)
}

// A child request's idle timer may expire while the transfer is still live.
// Retry exactly that range once. Never retry a parent cancellation or bad data.
func readGiteaPartWithIdle(ctx context.Context, url string, start, end, size int64, idle time.Duration) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := fetchGiteaPart(ctx, url, start, end, size, idle)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !errors.Is(err, context.Canceled) {
			return data, err
		}
	}
	return nil, fmt.Errorf("Gitea download stalled twice at byte %d. Resume the cached transfer", start)
}

func fetchGiteaPart(ctx context.Context, url string, start, end, size int64, idle time.Duration) ([]byte, error) {
	response, err := giteaRangeReader(ctx, end, idle)(url, start)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil, errRangeIgnored
	}
	want := fmt.Sprintf("bytes %d-%d/%d", start, end, size)
	if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Range") != want {
		return nil, fmt.Errorf("unexpected Gitea range at %d", start)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, end-start+2))
	if err == nil && int64(len(data)) != end-start+1 {
		err = fmt.Errorf("wrong Gitea range length at %d", start)
	}
	return data, err
}

var errRangeIgnored = fmt.Errorf("server ignored bounded range")

// One digest-bound partial per patch, outside the guest and its backups.
// The worker serializes recovery jobs. A retry rehashes the whole prefix.
func patchCache(dataDir string) (*os.File, error) {
	dir := filepath.Join(dataDir, "cache", "patches")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, giteaTarget+".partial")
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid patch cache")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
}

// Read progress with the existing guest heartbeat.
func (mi *managedInstance) patchProgress() *protocol.PatchProgress {
	if mi.patchPhase == "" {
		return nil
	}
	result := &protocol.PatchProgress{Phase: mi.patchPhase, Size: giteaBytes}
	if mi.patchFile != nil {
		if st, err := mi.patchFile.Stat(); err == nil {
			result.Received = min(st.Size(), int64(giteaBytes))
		}
	}
	return result
}

func (mi *managedInstance) patchStage(phase string, file *os.File) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	mi.patchPhase, mi.patchFile = phase, file
}

func (a *PocketLinuxAdapter) patchGitea(ctx context.Context, mi *managedInstance, p protocol.RecoveryRequest) (any, error) {
	mi.mu.Lock()
	spec := mi.spec
	if spec.Appliance != "gitea" || len(spec.Command) != 1 || spec.Command[0] != "/opt/gitea/start-gitea.sh" || p.Revision != giteaPair || p.Once {
		mi.mu.Unlock()
		return nil, fmt.Errorf("unsupported Gitea update request")
	}
	if mi.status != protocol.StateStopped || mi.pid != 0 || mi.archiving {
		mi.mu.Unlock()
		return nil, fmt.Errorf("stop Gitea before installing the patch")
	}
	mi.archiving = true
	mi.patchPhase = "checking"
	mi.updateApproval = ""
	mi.mu.Unlock()
	defer func() { mi.mu.Lock(); mi.archiving = false; mi.patchPhase = ""; mi.patchFile = nil; mi.mu.Unlock() }()
	root, err := os.OpenRoot(mi.rootfsDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if giteaDigest(root) != giteaBase {
		return nil, fmt.Errorf("Gitea version changed, check again")
	}
	dir := filepath.Join(a.cfg.DataDir, "recovery", spec.ID)
	repo, err := vault.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("configure incremental backups before patching Gitea")
	}
	if _, free := readDiskMB(a.cfg.DataDir); free < 1280 {
		return nil, fmt.Errorf("insufficient space for Gitea and a recovery point")
	}
	transferCtx, cancel := context.WithTimeout(ctx, 25*time.Minute)
	defer cancel()
	fetch := a.fetchGitea

	tmp, err := patchCache(a.cfg.DataDir)
	if err != nil {
		return nil, err
	}
	defer tmp.Close()
	mi.patchStage("downloading", tmp)
	// Keep the guest reserved but let other guests use the backup engine during a slow download.
	a.patchOwner = p.Instance
	err = func() error {
		a.recoveryMu.Unlock()
		defer a.recoveryMu.Lock()
		layer := registryLayer{Size: giteaBytes, Digest: "sha256:" + giteaTarget}
		if fetch == nil {
			return downloadGitea(transferCtx, giteaURL, layer, tmp, 1<<20)
		}
		return downloadLayer(transferCtx, fetch, giteaURL, layer, tmp)
	}()
	a.patchOwner = ""
	if err != nil {
		if st, e := tmp.Stat(); e == nil && st.Size() >= giteaBytes {
			os.Remove(tmp.Name())
		}
		return nil, fmt.Errorf("Gitea download failed verification: %w", err)
	}
	cancel()
	if _, err = tmp.Seek(0, 0); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	mi.patchStage("backup", tmp)
	if err = a.captureStopped(ctx, repo, mi, giteaPair); err != nil {
		return nil, fmt.Errorf("Gitea unchanged. Backup failed: %w", err)
	}
	saved, err := vault.Open(dir)
	if err != nil || len(saved.Points) == 0 || len(repo.Points) == 0 || saved.Points[0].BeforeUpdate != giteaPair || !saved.Points[0].At.Equal(repo.Points[0].At) {
		return nil, fmt.Errorf("Gitea unchanged. Recovery point missing")
	}
	saved.Points = saved.Points[:1]
	mi.patchStage("verifying", tmp)
	if err = saved.Audit(ctx); err != nil {
		return nil, fmt.Errorf("Gitea unchanged. Recovery point failed verification")
	}
	mi.patchStage("installing", tmp)
	stage := "opt/gitea/.patch-" + rand.Text()
	out, err := root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return nil, err
	}
	defer root.Remove(stage)
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), tmp)
	if err == nil {
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil || n != giteaBytes || fmt.Sprintf("%x", h.Sum(nil)) != giteaTarget {
		return nil, fmt.Errorf("Gitea staging failed")
	}
	if giteaDigest(root) != giteaBase {
		return nil, fmt.Errorf("Gitea changed during backup")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = root.Rename(stage, giteaPath); err != nil {
		return nil, err
	}
	os.Remove(tmp.Name())
	return updateStatus{Auto: spec.AutoUpdate, Boot: spec.AutoStart, Binary: giteaStatus(root, saved, true), Detail: "Gitea 1.23.8 installed. Start the service and verify your repositories."}, nil
}
