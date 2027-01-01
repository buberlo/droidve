package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/buberlo/droidve/internal/gateway"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/creack/pty"
)

const (
	AdapterPocketLinux = "linux-pocketlinux"
	AdapterHostExec    = "host-exec"
	maxLogFileBytes    = 8 * 1024 * 1024 // rotate at 8 MiB to protect flash storage
)

// ImageFetcher downloads and verifies a remote appliance archive (controller://, http://, https://)
// into local cache and returns the local filesystem path.
type ImageFetcher func(ctx context.Context, rawURL, expectedSHA256, arch string) (string, error)

// PocketLinuxConfig configures the PocketLinuxAdapter.
type PocketLinuxConfig struct {
	DataDir      string
	RuntimeBin   string       // path to droidve-runtime binary; empty enables host-exec fallback
	ExtractBin   string       // optional path to droidve-extract binary
	ApplianceDir string       // directory containing prebuilt rootfs tarballs
	ImageFetcher ImageFetcher // optional fetcher for controller:// and http(s):// rootfs sources
}

type managedInstance struct {
	rollbackReady  bool
	updateNotice   string
	lastScan       time.Time
	patchPhase     string
	patchFile      *os.File
	updateApproval string
	failedRevision string // guarded by recoveryMu, like updateApproval
	failedBackup   string
	approvalUntil  time.Time
	layerFile      *os.File
	layerProgress  protocol.InstallProgress
	archiving      bool
	mu             sync.Mutex
	spec           protocol.InstanceSpec
	dir            string
	rootfsDir      string
	dataDir        string
	runtimeDir     string
	snapsDir       string
	status         protocol.InstanceState
	pid            int
	exitCode       int
	lastError      string
	startedAt      *time.Time
	cmd            *exec.Cmd
	ptmx           *os.File
	stdinPipe      io.WriteCloser
	waitDone       chan struct{}
	ring           *RingBuffer
	subscribers    map[string]*consoleSub
}

type consoleSub struct {
	sessionID string
	inst      *managedInstance
	ch        chan []byte
	once      sync.Once
}

func (c *consoleSub) SessionID() string     { return c.sessionID }
func (c *consoleSub) Output() <-chan []byte { return c.ch }

func (c *consoleSub) Write(p []byte) error {
	c.inst.mu.Lock()
	ptmx := c.inst.ptmx
	stdin := c.inst.stdinPipe
	c.inst.mu.Unlock()
	if ptmx != nil {
		_, err := ptmx.Write(p)
		return err
	}
	if stdin != nil {
		_, err := stdin.Write(p)
		return err
	}
	return errors.New("instance is not running")
}

func (c *consoleSub) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return nil
	}
	c.inst.mu.Lock()
	ptmx := c.inst.ptmx
	c.inst.mu.Unlock()
	if ptmx == nil {
		return nil
	}
	return pty.Setsize(ptmx, &pty.Winsize{Cols: cols, Rows: rows})
}

func (c *consoleSub) Close() error {
	c.once.Do(func() {
		c.inst.mu.Lock()
		delete(c.inst.subscribers, c.sessionID)
		c.inst.mu.Unlock()
		close(c.ch)
	})
	return nil
}

// PocketLinuxAdapter manages headless userspace Linux guests via droidve-runtime
// (or host-exec fallback when --runtime-bin is unset or adapter is explicitly host-exec).
type PocketLinuxAdapter struct {
	fetchGitea registryGet
	cpu        cpuSampler
	recoveryMu sync.Mutex
	patchOwner string // guarded by recoveryMu; reserves the shared patch cache during HTTPS
	cfg        PocketLinuxConfig
	instRoot   string
	mu         sync.RWMutex
	instances  map[string]*managedInstance
	blocked    map[string]protocol.InstanceInfo
}

// NewPocketLinuxAdapter initializes the adapter and loads any previously created instances from disk.
func NewPocketLinuxAdapter(cfg PocketLinuxConfig) (*PocketLinuxAdapter, error) {
	if cfg.DataDir == "" {
		cfg.DataDir = "./agent-data"
	}
	// The child changes its working directory before starting PocketLinux.
	// Resolve paths against the worker's cwd, including the default ./agent-data.
	for _, name := range []*string{&cfg.DataDir, &cfg.RuntimeBin, &cfg.ExtractBin} {
		if *name == "" {
			continue
		}
		absolute, err := filepath.Abs(*name)
		if err != nil {
			return nil, fmt.Errorf("resolve worker path: %w", err)
		}
		*name = absolute
	}
	instRoot := filepath.Join(cfg.DataDir, "instances")
	if err := os.MkdirAll(instRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create instances dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "tmp"), 0o700); err != nil {
		return nil, fmt.Errorf("create runtime tmp dir: %w", err)
	}

	a := &PocketLinuxAdapter{
		cfg:       cfg,
		instRoot:  instRoot,
		instances: make(map[string]*managedInstance),
		blocked:   make(map[string]protocol.InstanceInfo),
	}
	if err := a.loadExisting(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *PocketLinuxAdapter) Name() string {
	if a.cfg.RuntimeBin != "" {
		return AdapterPocketLinux
	}
	return AdapterHostExec
}

func (a *PocketLinuxAdapter) Adapters() []string {
	if a.cfg.RuntimeBin != "" {
		return []string{AdapterPocketLinux, AdapterHostExec}
	}
	return []string{AdapterHostExec}
}

func (a *PocketLinuxAdapter) Capabilities() []string {
	return []string{
		protocol.CapHeadless,
		protocol.CapMultiInstance,
		protocol.CapTextConsole,
		protocol.CapSnapshotFS,
		protocol.CapGuestExec,
		protocol.CapPortMapping,
		protocol.CapPhotoStack, protocol.CapGiteaOwner,
	}
}

func (a *PocketLinuxAdapter) loadExisting() error {
	entries, err := os.ReadDir(a.instRoot)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(a.instRoot, e.Name())
		if e := recoverInterrupted(dir); e != nil {
			return e
		}
		cfgPath := filepath.Join(dir, "config.json")
		raw, err := os.ReadFile(cfgPath)
		if os.IsNotExist(err) {
			continue
		}
		var spec protocol.InstanceSpec
		if err != nil || !protocol.CompatibleSettings(raw, &spec) || (spec.ID != "" && spec.ID != e.Name()) {
			a.blocked[e.Name()] = protocol.InstanceInfo{ID: e.Name(), Name: e.Name(), Status: protocol.StateFailed, SettingsBlocked: true, LastError: "Guest settings are unreadable or incompatible. Check storage and restart the worker with a compatible DroidVE version. Guest files are preserved."}
			continue
		}
		if spec.ID == "" {
			spec.ID = e.Name()
		}
		mi := a.newManaged(spec, dir)
		// Pre-populate ring buffer from existing console log tail if present
		if logBytes, err := os.ReadFile(filepath.Join(mi.runtimeDir, "console.log")); err == nil && len(logBytes) > 0 {
			mi.ring.Write(logBytes)
		}
		a.instances[spec.ID] = mi
	}
	return nil
}

func (a *PocketLinuxAdapter) newManaged(spec protocol.InstanceSpec, dir string) *managedInstance {
	return &managedInstance{
		spec:        spec,
		dir:         dir,
		rootfsDir:   filepath.Join(dir, "rootfs"),
		dataDir:     filepath.Join(dir, "data"),
		runtimeDir:  filepath.Join(dir, "runtime"),
		snapsDir:    filepath.Join(dir, "snapshots"),
		status:      protocol.StateStopped,
		ring:        NewRingBuffer(256 * 1024),
		subscribers: make(map[string]*consoleSub),
	}
}

func (a *PocketLinuxAdapter) useHostExec(spec protocol.InstanceSpec) bool {
	if spec.Adapter == AdapterHostExec {
		return true
	}
	return a.cfg.RuntimeBin == ""
}

func (a *PocketLinuxAdapter) Create(ctx context.Context, spec protocol.InstanceSpec) (protocol.InstanceInfo, error) {
	if spec.ID == "" {
		spec.ID = "vm-" + crypto.RandomHex(4)
	}
	if spec.Name == "" {
		spec.Name = spec.ID
	}
	if spec.Adapter == "" {
		if a.cfg.RuntimeBin != "" {
			spec.Adapter = AdapterPocketLinux
		} else {
			spec.Adapter = AdapterHostExec
		}
	}
	if len(spec.Command) == 0 {
		spec.Command = []string{"/bin/sh", "-i"}
	}
	if spec.CreatedAt.IsZero() {
		spec.CreatedAt = time.Now().UTC()
	}

	// Never expose bootstrap credentials in inventory, heartbeat or instance config.
	var initial string
	pkg, managed := protocol.ServicePackages[spec.Appliance]
	managed = managed && len(spec.Command) == 1 && spec.Command[0] == protocol.ServiceStart
	var redisPassword string
	if managed && pkg.ID == "immich" {
		redisPassword = spec.Env["DVE_REDIS_PASSWORD"]
		if len(redisPassword) < 16 || len(redisPassword) > 128 || strings.ContainsAny(redisPassword, "\n\r\x00") {
			return protocol.InstanceInfo{}, fmt.Errorf("Immich requires a Redis password")
		}
		for _, field := range []string{"DVE_PG_PORT", "DVE_REDIS_PORT"} {
			n, e := strconv.ParseUint(spec.Env[field], 10, 16)
			if e != nil || n < 1024 {
				return protocol.InstanceInfo{}, fmt.Errorf("invalid database port")
			}
		}
	}
	gitea := spec.Appliance == "gitea" && len(spec.Command) == 1 && spec.Command[0] == "/opt/gitea/start-gitea.sh"
	if managed && pkg.NeedsPassword || spec.Appliance == "filebrowser" || gitea {
		initial = spec.Env["DVE_INITIAL_PASSWORD"]
		if len(initial) < 16 || len(initial) > 128 || strings.ContainsAny(initial, "\n\r\x00") {
			return protocol.InstanceInfo{}, fmt.Errorf("This application requires a 16–128 byte initial password")
		}
		clean := map[string]string{}
		for k, v := range spec.Env {
			if k != "DVE_INITIAL_PASSWORD" && k != "DVE_REDIS_PASSWORD" {
				clean[k] = v
			}
		}
		spec.Env = clean
	}
	if !filepath.IsLocal(spec.ID) || spec.ID == "." || filepath.Base(spec.ID) != spec.ID {
		return protocol.InstanceInfo{}, fmt.Errorf("invalid guest ID")
	}
	dir := filepath.Join(a.instRoot, spec.ID)
	a.mu.Lock()
	if _, exists := a.instances[spec.ID]; exists {
		a.mu.Unlock()
		return protocol.InstanceInfo{}, fmt.Errorf("instance %s already exists", spec.ID)
	}
	if managed && pkg.ID == "open-webui" {
		id := spec.Env["DVE_MODEL_ID"]
		delete(spec.Env, "DVE_MODEL_ID")
		delete(spec.Env, "DVE_MODEL_PORT")
		if id != "" {
			if err := a.bindModel(&spec, id); err != nil {
				a.mu.Unlock()
				return protocol.InstanceInfo{}, err
			}
		}
	}
	if managed {
		_, free := readDiskMB(a.cfg.DataDir)
		var existing []protocol.InstanceInfo
		for _, other := range a.instances {
			other.mu.Lock()
			existing = append(existing, other.snapshotInfo())
			other.mu.Unlock()
		}
		if e := servicePreflight(spec, existing, free); e != nil {
			a.mu.Unlock()
			return protocol.InstanceInfo{}, e
		}
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		a.mu.Unlock()
		return protocol.InstanceInfo{}, fmt.Errorf("guest directory unavailable: %w", err)
	}
	mi := a.newManaged(spec, dir)
	mi.status = protocol.StateCreating
	a.instances[spec.ID] = mi
	a.mu.Unlock()

	for _, d := range []string{mi.dir, mi.rootfsDir, mi.dataDir, mi.runtimeDir, mi.snapsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			a.cleanupFailedCreate(spec.ID, dir)
			return protocol.InstanceInfo{}, err
		}
	}

	debianSetup := managed && pkg.Registry == "" && len(pkg.Debian) > 0
	if debianSetup {
		mi.trackLayer(nil, protocol.InstallProgress{Stage: "Preparing Debian base"})
	}
	var installErr error
	if spec.Appliance == "droidx" {
		installErr = a.provisionDroidX(ctx, spec, mi.rootfsDir)
	} else if managed && pkg.Registry != "" {
		if spec.RootfsSHA256 != pkg.SHA256 || spec.RootfsSource != pkg.Manifest().Image.URL {
			installErr = fmt.Errorf("registry package mismatch")
		} else {
			installErr = installOCI(ctx, pkg, mi.rootfsDir, filepath.Join(a.cfg.DataDir, "cache", "layers"), mi.trackLayer)
		}
	} else {
		installErr = a.provisionRootfs(ctx, spec, mi.rootfsDir)
	}
	if err := installErr; err != nil {
		a.cleanupFailedCreate(spec.ID, dir)
		return protocol.InstanceInfo{}, err
	}

	if managed {
		if debianSetup {
			mi.trackLayer(nil, protocol.InstallProgress{Stage: "Installing Debian packages for " + pkg.Title})
		}
		if err := a.installPackage(ctx, spec, mi.rootfsDir, pkg); err != nil {
			a.cleanupFailedCreate(spec.ID, dir)
			return protocol.InstanceInfo{}, err
		}
	}
	if initial != "" {
		root, err := os.OpenRoot(mi.rootfsDir)
		if err == nil {
			if gitea {
				var launcher []byte
				launcher, err = protocol.GiteaLauncher()
				if err == nil {
					err = root.WriteFile("opt/gitea/start-gitea.sh", launcher, 0700)
				}
			}
			if err == nil {
				err = root.WriteFile("var/lib/"+spec.Appliance+"/.initial", []byte(initial), 0600)
			}
			if err == nil && redisPassword != "" {
				err = root.WriteFile("var/lib/immich/.redis-password", []byte(redisPassword), 0600)
			}
			root.Close()
		}
		if err != nil {
			a.cleanupFailedCreate(spec.ID, dir)
			return protocol.InstanceInfo{}, err
		}
	}
	if err := saveInstanceConfig(mi.dir, spec); err != nil {
		a.cleanupFailedCreate(spec.ID, dir)
		return protocol.InstanceInfo{}, err
	}

	mi.mu.Lock()
	mi.status = protocol.StateStopped
	info := mi.snapshotInfo()
	mi.mu.Unlock()
	return info, nil
}

func (a *PocketLinuxAdapter) cleanupFailedCreate(id, dir string) {
	a.mu.Lock()
	delete(a.instances, id)
	a.mu.Unlock()
	_ = os.RemoveAll(dir)
}

func (a *PocketLinuxAdapter) provisionRootfs(ctx context.Context, spec protocol.InstanceSpec, dstRootfs string) error {
	src := strings.TrimSpace(spec.RootfsSource)
	if src == "" {
		return nil
	}
	src = protocol.ResolveImageURL(src, spec.Arch)

	var resolved string
	if strings.HasPrefix(src, "controller://") || strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		if a.cfg.ImageFetcher == nil {
			return fmt.Errorf("cannot fetch remote rootfs %q: no image fetcher configured", src)
		}
		localPath, err := a.cfg.ImageFetcher(ctx, src, spec.RootfsSHA256, spec.Arch)
		if err != nil {
			return err
		}
		resolved = localPath
	} else {
		resolved = strings.TrimPrefix(src, "local://")
		if !filepath.IsAbs(resolved) && a.cfg.ApplianceDir != "" {
			candidate := filepath.Join(a.cfg.ApplianceDir, resolved)
			if _, err := os.Stat(candidate); err == nil {
				resolved = candidate
			}
		}
		if _, err := os.Stat(resolved); err != nil {
			// In host-exec fallback mode, allow missing local rootfs tarball so tests/dev work seamlessly
			if a.useHostExec(spec) {
				log.Printf("[runtime] host-exec mode: ignoring missing rootfs_source %q", src)
				return nil
			}
			return fmt.Errorf("rootfs source %q not found: %w", resolved, err)
		}
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return fmt.Errorf("rootfs source %q not found: %w", resolved, err)
	}
	if info.IsDir() {
		return CopyDir(resolved, dstRootfs)
	}
	if spec.RootfsSHA256 != "" {
		gotSum, err := FileSHA256(resolved)
		if err != nil {
			return fmt.Errorf("hash rootfs archive %q: %w", resolved, err)
		}
		if !strings.EqualFold(gotSum, spec.RootfsSHA256) {
			return fmt.Errorf("rootfs archive SHA-256 mismatch: expected %s got %s", spec.RootfsSHA256, gotSum)
		}
	}

	// Archive extraction: use --extract-bin if provided, else pure-Go tar.gz extractor
	if a.cfg.ExtractBin != "" {
		cmd := exec.CommandContext(ctx, a.cfg.ExtractBin, "--extract", resolved, "--dest", dstRootfs)
		cmd.Env = append(os.Environ(), "TMPDIR="+filepath.Join(a.cfg.DataDir, "tmp"))
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("droidve-extract failed: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if strings.HasSuffix(strings.ToLower(resolved), ".tar.zst") {
		return fmt.Errorf("cannot extract .tar.zst archive %q without --extract-bin (droidve-extract)", filepath.Base(resolved))
	}
	return ExtractTarGz(resolved, dstRootfs)
}

func (a *PocketLinuxAdapter) Start(ctx context.Context, id string) (protocol.InstanceInfo, error) {
	return a.startGuest(ctx, id, false)
}

func (a *PocketLinuxAdapter) Autostart(ctx context.Context, id string) (protocol.InstanceInfo, error) {
	return a.startGuest(ctx, id, true)
}

func (a *PocketLinuxAdapter) startGuest(ctx context.Context, id string, automatic bool) (protocol.InstanceInfo, error) {
	mi, ok := a.getManaged(id)
	if !ok {
		return protocol.InstanceInfo{}, fmt.Errorf("instance %s not found", id)
	}

	mi.mu.Lock()
	if mi.status == protocol.StateCreating {
		mi.mu.Unlock()
		return protocol.InstanceInfo{}, fmt.Errorf("installation is still in progress")
	}
	if mi.archiving || mi.status == protocol.StateStopping {
		mi.mu.Unlock()
		return protocol.InstanceInfo{}, fmt.Errorf("guest is stopping or an offline operation is in progress")
	}
	if mi.status == protocol.StateRunning || mi.status == protocol.StateStarting {
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, nil
	}
	if automatic && !mi.spec.AutoStart {
		mi.mu.Unlock()
		return protocol.InstanceInfo{}, fmt.Errorf("automatic start disabled")
	}
	mi.status = protocol.StateStarting
	mi.lastError = ""
	spec := mi.spec
	mi.mu.Unlock()

	dependencyErr := a.checkServiceDependencies(spec)
	if automatic && dependencyErr == nil {
		dependencyErr = WaitServicePorts(ctx, spec)
		if dependencyErr == nil {
			dependencyErr = a.checkServiceDependencies(spec)
		}
	}
	if err := dependencyErr; err != nil {
		mi.mu.Lock()
		mi.status = protocol.StateStopped
		mi.lastError = err.Error()
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, err
	}
	var cmd *exec.Cmd
	closeDesktop := func() {}
	if spec.Appliance == "droidx" {
		var e error
		cmd, e = a.umlCommand(spec, mi)
		if e == nil {
			dir := filepath.Join(mi.runtimeDir, "gui")
			extras := filepath.Join(mi.runtimeDir, "empty")
			if spec.Env["DVE_WINE"] == "1" {
				extras = filepath.Join(mi.rootfsDir, "extras")
			}
			closeDesktop, e = openDesktop(spec.ID, dir, extras)
			if e == nil && spec.Env["DVE_WEB"] == "1" {
				var shutdown func()
				shutdown, e = gateway.OpenUML(dir)
				closeScreen := closeDesktop
				if e != nil {
					closeScreen()
				} else {
					closeDesktop = func() { shutdown(); closeScreen() }
				}
			}
		}
		if e != nil {
			mi.mu.Lock()
			mi.status = protocol.StateFailed
			mi.lastError = e.Error()
			info := mi.snapshotInfo()
			mi.mu.Unlock()
			return info, e
		}
	} else if a.useHostExec(spec) {
		cmd = exec.Command(spec.Command[0], spec.Command[1:]...)
		if spec.WorkDir != "" {
			if st, err := os.Stat(spec.WorkDir); err == nil && st.IsDir() {
				cmd.Dir = spec.WorkDir
			}
		}
		if cmd.Dir == "" {
			cmd.Dir = mi.dataDir
		}
	} else {
		args := []string{"--root", mi.rootfsDir, "--instance-id", spec.ID}
		if spec.WorkDir != "" {
			args = append(args, "--cwd", spec.WorkDir)
		}
		if spec.Fakeroot != nil && !*spec.Fakeroot {
			args = append(args, "--fakeroot", "0")
		}
		// Rust's alternate signal stack in Vaultwarden faults during startup.
		// Keep the default alternate stack policy for Go and all other guests.
		if spec.Appliance == "vaultwarden" && len(spec.Command) == 1 && spec.Command[0] == protocol.ServiceStart {
			args = append(args, "--thread-stack")
		}
		args = append(args, "--")
		args = append(args, spec.Command...)
		cmd = exec.Command(a.cfg.RuntimeBin, args...)
		cmd.Dir = mi.dir
	}

	env := os.Environ()
	env = append(env,
		"DROIDVE_INSTANCE_ID="+spec.ID,
		"DROIDVE_INSTANCE_DIR="+mi.dir,
		"DROIDVE_ROOTFS="+mi.rootfsDir,
		"DROIDVE_DATA_DIR="+mi.dataDir,
		"DROIDVE_RUNTIME_DIR="+mi.runtimeDir,
	)
	if !a.useHostExec(spec) {
		// Android's inherited PATH contains host tools only. Manifest values still take precedence.
		env = append(env, "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	}
	hasTerm := false
	for k, v := range spec.Env {
		if k == "TERM" {
			hasTerm = true
		}
		env = append(env, k+"="+v)
	}
	if spec.Appliance == "nextcloud" {
		env = append(env, "DVE_LAN_IP="+crypto.PreferredLANIP())
	}
	if !hasTerm {
		env = append(env, "TERM=xterm-256color")
	}
	if spec.Appliance != "droidx" {
		cmd.Env = env
	}

	// Start attached to a real PTY (pty.StartWithSize sets Setsid+Setctty creating a dedicated process group).
	// If PTY allocation is unavailable in a restricted sandbox, fall back to pipes + Setpgid: true.
	var (
		ptmx      *os.File
		outReader io.ReadCloser
		stdinPipe io.WriteCloser
		startErr  error
	)

	ptmx, startErr = pty.StartWithSize(cmd, &pty.Winsize{Cols: 120, Rows: 34})
	if startErr == nil {
		outReader = ptmx
	} else {
		log.Printf("[runtime] pty unavailable for %s (%v), falling back to pipes + Setpgid", spec.ID, startErr)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		stdinPipe, startErr = cmd.StdinPipe()
		if startErr == nil {
			pr, pw, pipeErr := os.Pipe()
			if pipeErr != nil {
				startErr = pipeErr
			} else {
				cmd.Stdout = pw
				cmd.Stderr = pw
				startErr = cmd.Start()
				pw.Close()
				if startErr != nil {
					pr.Close()
				} else {
					outReader = pr
				}
			}
		}
	}

	if startErr != nil {
		closeDesktop()
		mi.mu.Lock()
		mi.status = protocol.StateFailed
		mi.lastError = startErr.Error()
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, fmt.Errorf("start instance %s: %w", id, startErr)
	}

	now := time.Now().UTC()
	waitDone := make(chan struct{})
	pid := cmd.Process.Pid
	_ = os.WriteFile(filepath.Join(mi.runtimeDir, "pid"), []byte(fmt.Sprintf("%d\n", pid)), 0o644)

	mi.mu.Lock()
	mi.cmd = cmd
	mi.ptmx = ptmx
	mi.stdinPipe = stdinPipe
	mi.pid = pid
	mi.startedAt = &now
	mi.status = protocol.StateRunning
	mi.waitDone = waitDone
	if a.useHostExec(spec) {
		mi.spec.Adapter = AdapterHostExec
	}
	info := mi.snapshotInfo()
	mi.mu.Unlock()

	// Stream PTY/pipe output to log file + ring buffer + console subscribers
	go a.pumpOutput(mi, outReader)

	// Reap child process and update state on exit
	go func() {
		err := cmd.Wait()
		closeDesktop()
		if ptmx != nil {
			_ = ptmx.Close()
		}
		if stdinPipe != nil {
			_ = stdinPipe.Close()
		}
		_ = os.Remove(filepath.Join(mi.runtimeDir, "pid"))

		mi.mu.Lock()
		wasStopping := mi.status == protocol.StateStopping
		mi.cmd = nil
		mi.ptmx = nil
		mi.stdinPipe = nil
		mi.pid = 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				mi.exitCode = exitErr.ExitCode()
			} else {
				mi.exitCode = -1
			}
			if wasStopping {
				mi.status = protocol.StateStopped
				mi.lastError = ""
			} else {
				mi.status = protocol.StateFailed
				mi.lastError = err.Error()
			}
		} else {
			mi.exitCode = 0
			mi.status = protocol.StateStopped
			mi.lastError = ""
		}
		mi.mu.Unlock()
		close(waitDone)
	}()

	return info, nil
}

func (a *PocketLinuxAdapter) pumpOutput(mi *managedInstance, r io.ReadCloser) {
	if r == nil {
		return
	}
	logPath := filepath.Join(mi.runtimeDir, "console.log")
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	defer func() {
		if logFile != nil {
			_ = logFile.Close()
		}
		_ = r.Close()
	}()

	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])

			mi.ring.Write(chunk)

			if logFile != nil {
				_, _ = logFile.Write(chunk)
				if st, serr := logFile.Stat(); serr == nil && st.Size() > maxLogFileBytes {
					_ = logFile.Close()
					_ = os.Rename(logPath, logPath+".1")
					logFile, _ = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
				}
			}

			mi.mu.Lock()
			for _, sub := range mi.subscribers {
				select {
				case sub.ch <- chunk:
				default:
				}
			}
			mi.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (a *PocketLinuxAdapter) Stop(ctx context.Context, id string) (protocol.InstanceInfo, error) {
	mi, ok := a.getManaged(id)
	if !ok {
		return protocol.InstanceInfo{}, fmt.Errorf("instance %s not found", id)
	}

	mi.mu.Lock()
	if mi.status == protocol.StateStarting || mi.status == protocol.StateStopping {
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, fmt.Errorf("guest lifecycle transition in progress")
	}
	if mi.status != protocol.StateRunning {
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, nil
	}
	mi.status = protocol.StateStopping
	pid := mi.pid
	waitDone := mi.waitDone
	uml := mi.spec.Appliance == "droidx"
	interactiveShell := mi.ptmx != nil && len(mi.spec.Command) > 1 && mi.spec.Command[1] == "-i"
	mi.mu.Unlock()

	if uml && waitDone != nil {
		if shutdownUML(mi.runtimeDir) == nil {
			select {
			case <-waitDone:
				mi.mu.Lock()
				info := mi.snapshotInfo()
				mi.mu.Unlock()
				return info, nil
			case <-time.After(20 * time.Second):
			case <-ctx.Done():
			}
		}
		// Never force power off a writable Btrfs disk after a failed request.
		mi.mu.Lock()
		defer mi.mu.Unlock()
		if mi.pid == pid && mi.status == protocol.StateStopping {
			mi.status = protocol.StateRunning
			return mi.snapshotInfo(), fmt.Errorf("DroidX still running. Use poweroff inside the guest, then retry")
		}
		return mi.snapshotInfo(), nil
	}
	if pid > 0 {
		// SIGHUP tells services such as Gitea to replace themselves. Only hang up interactive shells.
		if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
		if interactiveShell {
			_ = syscall.Kill(-pid, syscall.SIGHUP)
		}
	}

	if waitDone != nil {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-waitDone:
		case <-timer.C:
			if pid > 0 {
				if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
			select {
			case <-waitDone:
			case <-time.After(2 * time.Second):
			}
		case <-ctx.Done():
		}
	}

	mi.mu.Lock()
	// Only cmd.Wait can confirm that no process still writes the filesystem.
	if mi.status == protocol.StateStopping || mi.pid != 0 {
		info := mi.snapshotInfo()
		mi.mu.Unlock()
		return info, fmt.Errorf("waiting for guest process to exit")
	}
	info := mi.snapshotInfo()
	mi.mu.Unlock()
	return info, nil
}

func (a *PocketLinuxAdapter) Restart(ctx context.Context, id string) (protocol.InstanceInfo, error) {
	if _, err := a.Stop(ctx, id); err != nil {
		return protocol.InstanceInfo{}, err
	}
	return a.Start(ctx, id)
}

func (a *PocketLinuxAdapter) Delete(ctx context.Context, id string) error {
	return a.deleteGuest(ctx, id, nil)
}

// RollbackPhotoDependency refuses to remove a replacement instance if an
// operator deleted and recreated a database during a long photo download.
func (a *PocketLinuxAdapter) RollbackPhotoDependency(ctx context.Context, created protocol.InstanceInfo) error {
	if created.CreatedAt.IsZero() || (created.Appliance != "postgresql" && created.Appliance != "redis") {
		return fmt.Errorf("invalid database identity")
	}
	return a.deleteGuest(ctx, created.ID, &created)
}

func (a *PocketLinuxAdapter) deleteGuest(ctx context.Context, id string, expected *protocol.InstanceInfo) error {
	a.recoveryMu.Lock()
	defer a.recoveryMu.Unlock()
	mi, ok := a.getManaged(id)
	if !ok {
		return fmt.Errorf("instance %s not found", id)
	}
	if expected != nil {
		mi.mu.Lock()
		match := mi.spec.CreatedAt.Equal(expected.CreatedAt) && mi.spec.Appliance == expected.Appliance
		mi.mu.Unlock()
		if !match {
			return fmt.Errorf("database identity changed")
		}
	}
	if err := a.CheckServiceConsumers(id); err != nil {
		return err
	}
	if _, err := a.Stop(ctx, id); err != nil {
		return err
	}

	mi.mu.Lock()
	if mi.pid != 0 || (mi.status != protocol.StateStopped && mi.status != protocol.StateFailed) || mi.archiving {
		mi.mu.Unlock()
		return fmt.Errorf("guest is busy")
	}
	mi.archiving = true
	for _, sub := range mi.subscribers {
		sub.once.Do(func() { close(sub.ch) })
	}
	mi.subscribers = make(map[string]*consoleSub)
	dir := mi.dir
	mi.mu.Unlock()

	a.mu.Lock()
	delete(a.instances, id)
	a.mu.Unlock()

	return os.RemoveAll(dir)
}

func (a *PocketLinuxAdapter) Clone(ctx context.Context, id, newName string) (protocol.InstanceInfo, error) {
	src, ok := a.getManaged(id)
	if !ok {
		return protocol.InstanceInfo{}, fmt.Errorf("instance %s not found", id)
	}

	src.mu.Lock()
	wasRunning := src.status == protocol.StateRunning
	srcSpec := src.spec
	srcDir := src.dir
	src.mu.Unlock()

	if wasRunning {
		if _, err := a.Stop(ctx, id); err != nil {
			return protocol.InstanceInfo{}, fmt.Errorf("stop source before clone: %w", err)
		}
	}

	newID := "vm-" + crypto.RandomHex(4)
	if newName == "" {
		newName = srcSpec.Name + "-clone"
	}
	newSpec := srcSpec
	newSpec.ID = newID
	newSpec.Name = newName
	newSpec.CreatedAt = time.Now().UTC()
	if srcSpec.Fakeroot != nil {
		v := *srcSpec.Fakeroot
		newSpec.Fakeroot = &v
	}
	// Copy slices/maps cleanly and avoid LAN port collisions by clearing LAN forward on clone
	if len(srcSpec.Command) > 0 {
		newSpec.Command = append([]string(nil), srcSpec.Command...)
	}
	if len(srcSpec.Env) > 0 {
		newSpec.Env = make(map[string]string, len(srcSpec.Env))
		for k, v := range srcSpec.Env {
			newSpec.Env[k] = v
		}
	}
	if len(srcSpec.Ports) > 0 {
		newSpec.Ports = make([]protocol.PortMapping, len(srcSpec.Ports))
		for i, p := range srcSpec.Ports {
			p.LAN = 0
			newSpec.Ports[i] = p
		}
	}

	dstDir := filepath.Join(a.instRoot, newID)
	if err := os.Mkdir(dstDir, 0755); err != nil {
		return protocol.InstanceInfo{}, err
	}
	dst := a.newManaged(newSpec, dstDir)
	for _, d := range []string{dst.dir, dst.rootfsDir, dst.dataDir, dst.runtimeDir, dst.snapsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			_ = os.RemoveAll(dstDir)
			return protocol.InstanceInfo{}, err
		}
	}

	if err := CopyDir(filepath.Join(srcDir, "rootfs"), dst.rootfsDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return protocol.InstanceInfo{}, fmt.Errorf("copy rootfs: %w", err)
	}
	if err := CopyDir(filepath.Join(srcDir, "data"), dst.dataDir); err != nil {
		_ = os.RemoveAll(dstDir)
		return protocol.InstanceInfo{}, fmt.Errorf("copy data: %w", err)
	}
	if err := saveInstanceConfig(dst.dir, newSpec); err != nil {
		_ = os.RemoveAll(dstDir)
		return protocol.InstanceInfo{}, err
	}

	a.mu.Lock()
	a.instances[newID] = dst
	a.mu.Unlock()

	if wasRunning {
		_, _ = a.Start(ctx, id)
	}

	dst.mu.Lock()
	info := dst.snapshotInfo()
	dst.mu.Unlock()
	return info, nil
}

func (a *PocketLinuxAdapter) Snapshot(ctx context.Context, id, name, description string) (protocol.SnapshotInfo, error) {
	if !a.recoveryMu.TryLock() {
		return protocol.SnapshotInfo{}, fmt.Errorf("another offline operation is in progress")
	}
	defer a.recoveryMu.Unlock()
	mi, ok := a.getManaged(id)
	if !ok {
		return protocol.SnapshotInfo{}, fmt.Errorf("instance %s not found", id)
	}

	// Cleanly stop guest before filesystem snapshot (per docs/konzept.md §4.4)
	if _, err := a.Stop(ctx, id); err != nil {
		return protocol.SnapshotInfo{}, fmt.Errorf("stop guest for snapshot: %w", err)
	}

	mi.mu.Lock()
	if mi.pid != 0 || (mi.status != protocol.StateStopped && mi.status != protocol.StateFailed) || mi.archiving {
		mi.mu.Unlock()
		return protocol.SnapshotInfo{}, fmt.Errorf("guest is busy")
	}
	mi.archiving = true
	mi.mu.Unlock()
	defer func() { mi.mu.Lock(); mi.archiving = false; mi.mu.Unlock() }()
	if name == "" {
		name = "snap-" + time.Now().UTC().Format("20060102-150405")
	}
	snapID := "snap-" + crypto.RandomHex(5)
	archivePath := filepath.Join(mi.snapsDir, snapID+".tar.gz")

	sum, size, err := CreateSnapshotArchive(mi.dir, []string{"config.json", "rootfs", "data"}, archivePath)
	if err != nil {
		return protocol.SnapshotInfo{}, fmt.Errorf("create snapshot archive: %w", err)
	}

	snap := protocol.SnapshotInfo{
		ID:          snapID,
		InstanceID:  id,
		Name:        name,
		Description: description,
		SHA256:      sum,
		SizeBytes:   size,
		CreatedAt:   time.Now().UTC(),
	}
	metaBytes, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return protocol.SnapshotInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(mi.snapsDir, snapID+".json"), metaBytes, 0o644); err != nil {
		return protocol.SnapshotInfo{}, err
	}
	_ = os.WriteFile(filepath.Join(mi.snapsDir, snapID+".sha256"), []byte(sum+"  "+snapID+".tar.gz\n"), 0o644)

	return snap, nil
}

func (a *PocketLinuxAdapter) ListSnapshots(ctx context.Context, id string) ([]protocol.SnapshotInfo, error) {
	mi, ok := a.getManaged(id)
	if !ok {
		return nil, fmt.Errorf("instance %s not found", id)
	}
	entries, err := os.ReadDir(mi.snapsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []protocol.SnapshotInfo{}, nil
		}
		return nil, err
	}
	var out []protocol.SnapshotInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(mi.snapsDir, e.Name()))
		if err != nil {
			continue
		}
		var snap protocol.SnapshotInfo
		if err := json.Unmarshal(raw, &snap); err == nil {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (a *PocketLinuxAdapter) RestoreSnapshot(ctx context.Context, id, snapID string) (protocol.InstanceInfo, error) {
	a.recoveryMu.Lock()
	defer a.recoveryMu.Unlock()
	if a.patchOwner != "" && a.patchOwner == id {
		return protocol.InstanceInfo{}, fmt.Errorf("Gitea patch in progress")
	}
	mi, ok := a.getManaged(id)
	if !ok {
		return protocol.InstanceInfo{}, fmt.Errorf("instance %s not found", id)
	}
	if !snapName.MatchString(snapID) {
		return protocol.InstanceInfo{}, fmt.Errorf("invalid snapshot name")
	}
	metaPath := filepath.Join(mi.snapsDir, snapID+".json")
	archivePath := filepath.Join(mi.snapsDir, snapID+".tar.gz")

	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		return protocol.InstanceInfo{}, fmt.Errorf("snapshot %s not found: %w", snapID, err)
	}
	var snap protocol.SnapshotInfo
	if err := json.Unmarshal(rawMeta, &snap); err != nil {
		return protocol.InstanceInfo{}, err
	}

	// Verify SHA-256 checksum before touching instance files!
	actualSum, err := FileSHA256(archivePath)
	if err != nil {
		return protocol.InstanceInfo{}, fmt.Errorf("read snapshot archive: %w", err)
	}
	if snap.SHA256 != "" && !strings.EqualFold(actualSum, snap.SHA256) {
		return protocol.InstanceInfo{}, fmt.Errorf("snapshot checksum mismatch: expected %s got %s", snap.SHA256, actualSum)
	}

	stage, e := os.MkdirTemp(a.cfg.DataDir, ".rollback-stage-")
	if e != nil {
		return protocol.InstanceInfo{}, e
	}
	defer os.RemoveAll(stage)
	limit := int64(16 << 30)
	if _, free := readDiskMB(stage); free > 0 {
		limit = min(limit, int64(free-512)<<20)
	}
	if e = unpackBackup(archivePath, stage, limit); e != nil {
		return protocol.InstanceInfo{}, e
	}
	var restored protocol.InstanceSpec
	b, e := os.ReadFile(filepath.Join(stage, "config.json"))
	if e != nil || !protocol.CompatibleSettings(b, &restored) || restored.ID != id {
		return protocol.InstanceInfo{}, fmt.Errorf("snapshot identity mismatch")
	}
	if _, err := a.Stop(ctx, id); err != nil {
		return protocol.InstanceInfo{}, err
	}
	mi.mu.Lock()
	defer mi.mu.Unlock()
	if mi.status != protocol.StateStopped || mi.pid != 0 {
		return protocol.InstanceInfo{}, fmt.Errorf("guest is not stopped")
	}
	if err := installTree(mi.dir, stage); err != nil {
		return protocol.InstanceInfo{}, err
	}
	mi.spec = restored
	return mi.snapshotInfo(), nil
}

func (a *PocketLinuxAdapter) Logs(ctx context.Context, id string, tailLines int) (string, error) {
	mi, ok := a.getManaged(id)
	if !ok {
		return "", fmt.Errorf("instance %s not found", id)
	}
	raw := string(mi.ring.Bytes())
	if raw == "" {
		if fileBytes, err := os.ReadFile(filepath.Join(mi.runtimeDir, "console.log")); err == nil {
			raw = string(fileBytes)
		}
	}
	if tailLines > 0 {
		lines := strings.Split(raw, "\n")
		if len(lines) > tailLines {
			lines = lines[len(lines)-tailLines:]
			raw = strings.Join(lines, "\n")
		}
	}
	return raw, nil
}

func (a *PocketLinuxAdapter) OpenConsole(ctx context.Context, id, sessionID string, cols, rows uint16) (ConsoleHandle, error) {
	mi, ok := a.getManaged(id)
	if !ok {
		return nil, fmt.Errorf("instance %s not found", id)
	}
	if sessionID == "" {
		sessionID = "con-" + crypto.RandomHex(6)
	}

	sub := &consoleSub{
		sessionID: sessionID,
		inst:      mi,
		ch:        make(chan []byte, 128),
	}

	mi.mu.Lock()
	mi.subscribers[sessionID] = sub
	backlog := mi.ring.Bytes()
	ptmx := mi.ptmx
	mi.mu.Unlock()

	if ptmx != nil && cols > 0 && rows > 0 {
		_ = pty.Setsize(ptmx, &pty.Winsize{Cols: cols, Rows: rows})
	}
	if len(backlog) > 0 {
		if len(backlog) > 16384 {
			backlog = backlog[len(backlog)-16384:]
		}
		select {
		case sub.ch <- backlog:
		default:
		}
	}
	return sub, nil
}

func (a *PocketLinuxAdapter) List() []protocol.InstanceInfo {
	a.mu.RLock()
	list := make([]*managedInstance, 0, len(a.instances))
	for _, mi := range a.instances {
		list = append(list, mi)
	}
	a.mu.RUnlock()

	out := make([]protocol.InstanceInfo, 0, len(list)+len(a.blocked))
	for _, info := range a.blocked {
		out = append(out, info)
	}
	for _, mi := range list {
		mi.mu.Lock()
		out = append(out, mi.snapshotInfo())
		mi.mu.Unlock()
	}
	a.cpu.measure(out)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (a *PocketLinuxAdapter) Get(id string) (protocol.InstanceInfo, bool) {
	if info, ok := a.blocked[id]; ok {
		return info, true
	}
	mi, ok := a.getManaged(id)
	if !ok {
		return protocol.InstanceInfo{}, false
	}
	mi.mu.Lock()
	info := mi.snapshotInfo()
	mi.mu.Unlock()
	return info, true
}

// Direct dependencies in the current catalog are standalone services.
func (a *PocketLinuxAdapter) shutdownOrder() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	var clients, services []string
	for id, mi := range a.instances {
		mi.mu.Lock()
		app := mi.spec.Appliance
		mi.mu.Unlock()
		if app == "immich" || app == "open-webui" {
			clients = append(clients, id)
		} else {
			services = append(services, id)
		}
	}
	return append(clients, services...)
}

func (a *PocketLinuxAdapter) StopAll(ctx context.Context) {
	for _, id := range a.shutdownOrder() {
		_, _ = a.Stop(ctx, id)
	}
}

func (a *PocketLinuxAdapter) getManaged(id string) (*managedInstance, bool) {
	a.mu.RLock()
	mi, ok := a.instances[id]
	a.mu.RUnlock()
	return mi, ok
}

func (mi *managedInstance) trackLayer(file *os.File, progress protocol.InstallProgress) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	mi.layerFile, mi.layerProgress = file, progress
}

// Use a copy so a later heartbeat
// cannot change the progress of a response already being serialized.
func (mi *managedInstance) installation() *protocol.InstallProgress {
	if mi.status != protocol.StateCreating {
		return nil
	}
	if mi.layerProgress.Stage != "" || mi.layerProgress.Package != "" {
		p := mi.layerProgress
		return &p
	}
	if mi.layerFile == nil {
		return nil
	}
	stat, err := mi.layerFile.Stat()
	if err != nil {
		return nil
	}
	progress := mi.layerProgress
	progress.Received = min(stat.Size(), progress.Size)
	return &progress
}

func (mi *managedInstance) snapshotInfo() protocol.InstanceInfo {
	ramMB := 0
	if mi.status == protocol.StateRunning && mi.pid > 0 {
		ramMB = ProcessRAMMiB(mi.pid)
	}
	var fakerootCopy *bool
	if mi.spec.Fakeroot != nil {
		v := *mi.spec.Fakeroot
		fakerootCopy = &v
	}
	notice := mi.updateNotice
	if mi.status == protocol.StateFailed && mi.rollbackReady {
		notice = "Service failed · Review recovery"
	}
	return protocol.InstanceInfo{
		ID:           mi.spec.ID,
		Installation: mi.installation(),
		PostgresID:   mi.spec.PostgresID, RedisID: mi.spec.RedisID, ModelID: mi.spec.ModelID,
		Patch:           mi.patchProgress(),
		Name:            mi.spec.Name,
		Appliance:       mi.spec.Appliance,
		Adapter:         mi.spec.Adapter,
		Fakeroot:        fakerootCopy,
		Status:          mi.status,
		PID:             mi.pid,
		ExitCode:        mi.exitCode,
		LastError:       mi.lastError,
		RootfsPath:      mi.rootfsDir,
		Command:         append([]string(nil), mi.spec.Command...),
		Env:             publicEnv(mi.spec.Env),
		Ports:           append([]protocol.PortMapping(nil), mi.spec.Ports...),
		RAMMiB:          ramMB,
		MemoryTargetMiB: mi.spec.MemoryTargetMiB,
		UpdateNotice:    notice,
		AutoUpdate:      mi.spec.AutoUpdate,
		AutoStart:       mi.spec.AutoStart,
		StartedAt:       mi.startedAt,
		CreatedAt:       mi.spec.CreatedAt,
	}
}

func saveInstanceConfig(instDir string, spec protocol.InstanceSpec) error {
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(instDir, ".new-config-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(instDir, "config.json"))
}

func publicEnv(env map[string]string) map[string]string {
	out := make(map[string]string, len(env))
	for k, v := range env {
		if k != "DVE_INITIAL_PASSWORD" && k != "DVE_REDIS_PASSWORD" {
			out[k] = v
		}
	}
	return out
}
