package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/containers"
	"github.com/buberlo/droidve/internal/discovery"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/runtime"
	"github.com/gorilla/websocket"
)

// Config configures the DroidVE node agent.
type Config struct {
	ControllerURL     string
	PairingCode       string
	PairingToken      string
	NodeID            string
	NodeToken         string
	NodeName          string
	DataDir           string
	RuntimeBin        string
	ExtractBin        string
	ApplianceDir      string
	InsecureTLS       bool
	CAFingerprint     string
	StatusAddr        string
	HeartbeatInterval time.Duration
	EnableLANProxy    bool
}

// Agent runs on each worker node (Android device or Linux/macOS host) and maintains
// an outbound WebSocket control connection to the central controller.
type Agent struct {
	cfg       Config
	adapter    *runtime.PocketLinuxAdapter
	containers *containers.Manager
	lifecycle  sync.Mutex

	statePath string
	stateMu   sync.RWMutex
	state     protocol.WorkerIdentity

	connMu    sync.RWMutex
	ws        *websocket.Conn
	wsWriteMu sync.Mutex
	connected bool
	approved  bool
	lastErr   string

	consoleMu sync.Mutex
	consoles  map[string]runtime.ConsoleHandle

	proxyMu    sync.Mutex
	lanProxies map[string][]io.Closer

	httpClient *http.Client
}

// New initializes the agent, runtime adapter, and loads persisted node credentials if any.
func New(cfg Config) (*Agent, error) {
	if cfg.DataDir == "" {
		cfg.DataDir = "./agent-data"
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 10 * time.Second
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create agent data dir: %w", err)
	}
	tmpDir := filepath.Join(cfg.DataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return nil, fmt.Errorf("create agent tmp dir: %w", err)
	}
	if os.Getenv("TMPDIR") == "" {
		_ = os.Setenv("TMPDIR", tmpDir)
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "cache", "images"), 0o755); err != nil {
		return nil, fmt.Errorf("create image cache dir: %w", err)
	}

	a := &Agent{
		cfg:        cfg,
		statePath:  filepath.Join(cfg.DataDir, "agent_state.json"),
		consoles:   make(map[string]runtime.ConsoleHandle),
		lanProxies: make(map[string][]io.Closer),
	}

	adapter, err := runtime.NewPocketLinuxAdapter(runtime.PocketLinuxConfig{
		DataDir:      cfg.DataDir,
		RuntimeBin:   cfg.RuntimeBin,
		ExtractBin:   cfg.ExtractBin,
		ApplianceDir: cfg.ApplianceDir,
		ImageFetcher: a.fetchImage,
	})
	if err != nil {
		return nil, fmt.Errorf("init runtime adapter: %w", err)
	}
	a.adapter = adapter
	mgr, err := containers.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("init container manager: %w", err)
	}
	a.containers = mgr
	if err := a.loadState(); err != nil {
		return nil, err
	}

	if cfg.ControllerURL != "" {
		a.state.ControllerURL = strings.TrimRight(cfg.ControllerURL, "/")
	}
	if cfg.NodeName != "" {
		a.state.NodeName = cfg.NodeName
	}
	if a.state.NodeName == "" {
		if hn, err := os.Hostname(); err == nil && hn != "" {
			a.state.NodeName = hn
		} else {
			a.state.NodeName = "droidve-node"
		}
	}
	if cfg.NodeID != "" {
		a.state.NodeID = cfg.NodeID
	}
	if cfg.NodeToken != "" {
		a.state.NodeToken = cfg.NodeToken
	}
	if cfg.CAFingerprint != "" {
		a.state.CAFingerprint = cleanFP(cfg.CAFingerprint)
	}

	a.httpClient = &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: a.tlsConfig(),
		},
	}

	return a, nil
}

// Adapter exposes the underlying PocketLinuxAdapter.
func (a *Agent) Adapter() *runtime.PocketLinuxAdapter {
	return a.adapter
}

// NodeID returns the registered node ID.
func (a *Agent) NodeID() string {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.state.NodeID
}

// IsConnected reports whether the outbound WebSocket is currently active.
func (a *Agent) IsConnected() bool {
	a.connMu.RLock()
	defer a.connMu.RUnlock()
	return a.connected
}

func (a *Agent) loadState() error {
	raw, err := os.ReadFile(a.statePath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !protocol.CompatibleSettings(raw, &a.state) {
		return fmt.Errorf("unsupported or invalid agent_state.json")
	}
	return nil
}

func (a *Agent) saveState() error {
	a.stateMu.RLock()
	st := a.state
	a.stateMu.RUnlock()

	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.statePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.statePath)
}

func cleanFP(fp string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(fp), ":", ""))
}

func (a *Agent) tlsConfig() *tls.Config {
	fp := cleanFP(a.state.CAFingerprint)
	if a.cfg.InsecureTLS {
		return &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true,
		}
	}
	if fp != "" {
		controller, parseErr := url.Parse(a.state.ControllerURL)
		return &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true,
			VerifyConnection: func(cs tls.ConnectionState) error {
				for _, cert := range cs.PeerCertificates {
					sum := sha256.Sum256(cert.Raw)
					if cert.IsCA && strings.EqualFold(hex.EncodeToString(sum[:]), fp) {
						if parseErr != nil || controller.Hostname() == "" {
							return errors.New("invalid controller URL")
						}
						roots := x509.NewCertPool()
						roots.AddCert(cert)
						_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: roots, DNSName: controller.Hostname()})
						return err
					}
				}
				return fmt.Errorf("controller TLS certificate does not match pinned CA fingerprint %s", fp)
			},
		}
	}
	return &tls.Config{MinVersion: tls.VersionTLS12}
}

// Run starts the local status server, ensures node pairing, and maintains the outbound WS connection.
func (a *Agent) Run(ctx context.Context) error {
	if a.cfg.StatusAddr != "" {
		go a.serveLocalStatus(ctx)
	}

	// Auto-discover controller on LAN if --controller was not specified
	if a.state.ControllerURL == "" {
		log.Printf("[agent] no --controller specified; probing LAN via UDP :%d...", discovery.DefaultPort)
		anns, err := discovery.Discover(ctx, discovery.DefaultPort, 3*time.Second, "")
		if err != nil || len(anns) == 0 {
			return fmt.Errorf("controller URL not set and LAN discovery found no controllers")
		}
		a.state.ControllerURL = strings.TrimRight(anns[0].ControllerURL, "/")
		if a.state.CAFingerprint == "" && anns[0].Fingerprint != "" {
			a.state.CAFingerprint = cleanFP(anns[0].Fingerprint)
			a.httpClient.Transport = &http.Transport{TLSClientConfig: a.tlsConfig()}
		}
		log.Printf("[agent] discovered controller: %s", a.state.ControllerURL)
	}

	// Register with pairing code if we don't have node credentials yet
	if a.state.NodeToken == "" || a.state.NodeID == "" {
		if a.cfg.PairingCode == "" {
			return errors.New("agent not paired yet: provide --pairing-code or --node-token + --node-id")
		}
		if err := a.pairWithController(ctx); err != nil {
			return fmt.Errorf("pairing failed: %w", err)
		}
	}

	for _, g := range startupOrder(a.adapter.List()) {
		if info, err := a.adapter.Autostart(ctx, g.ID); err == nil {
			a.startLANProxies(info)
		} else {
			log.Printf("autostart %s: %v", g.ID, err)
		}
	}
	go a.adapter.Scheduled(ctx)
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			a.closeAllLANProxies()
			return nil
		}

		err := a.connectAndServe(ctx)
		if ctx.Err() != nil {
			a.closeAllLANProxies()
			return nil
		}

		a.setStatus(false, a.approved, errStr(err))
		log.Printf("[agent] connection closed (%v); reconnecting in %s...", err, backoff)

		select {
		case <-ctx.Done():
			a.closeAllLANProxies()
			return nil
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff = min(backoff*2, 10*time.Second)
		}
	}
}

func (a *Agent) pairWithController(ctx context.Context) error {
	metrics := runtime.CollectHostMetrics(a.cfg.DataDir)
	reqBody := protocol.JoinRequest{
		PairingCode:    strings.TrimSpace(a.cfg.PairingCode),
		Token:          strings.TrimSpace(a.cfg.PairingToken),
		NodeName:       a.state.NodeName,
		Hostname:       metrics.Hostname,
		OS:             metrics.OS,
		Arch:           metrics.Arch,
		AndroidVersion: metrics.AndroidVersion,
		AndroidModel:   metrics.AndroidModel,
	}
	raw, _ := json.Marshal(reqBody)

	joinURL := a.state.ControllerURL + "/api/v1/cluster/join"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, joinURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("controller rejected join (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var joinRes protocol.JoinResponse
	if err := json.Unmarshal(body, &joinRes); err != nil {
		return fmt.Errorf("decode join response: %w", err)
	}

	a.stateMu.Lock()
	a.state.NodeID = joinRes.NodeID
	a.state.NodeName = joinRes.NodeName
	a.state.NodeToken = joinRes.NodeToken
	a.stateMu.Unlock()
	a.setStatus(false, joinRes.Approved, "")

	if err := a.saveState(); err != nil {
		log.Printf("[agent] warning: failed saving agent state: %v", err)
	}
	log.Printf("[agent] paired as node %s (%s), status=%s", joinRes.NodeName, joinRes.NodeID, joinRes.Status)
	return nil
}

func (a *Agent) wsEndpoint() (string, error) {
	u, err := url.Parse(a.state.ControllerURL)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "ws", "wss":
	default:
		u.Scheme = "wss"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/agent/ws"
	return u.String(), nil
}

func (a *Agent) connectAndServe(ctx context.Context) error {
	wsURL, err := a.wsEndpoint()
	if err != nil {
		return err
	}

	dialer := websocket.Dialer{
		TLSClientConfig:  a.tlsConfig(),
		HandshakeTimeout: 15 * time.Second,
	}
	headers := http.Header{}
	headers.Set("X-DroidVE-Node-ID", a.state.NodeID)
	headers.Set("X-DroidVE-Node-Token", a.state.NodeToken)

	conn, resp, err := dialer.DialContext(ctx, wsURL, headers)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			a.setStatus(false, false, "awaiting admin approval on controller")
			return errors.New("awaiting admin approval on controller")
		}
		return err
	}

	a.connMu.Lock()
	a.ws = conn
	a.connected = true
	a.approved = true
	a.lastErr = ""
	a.connMu.Unlock()

	defer func() {
		a.closeAllConsoles()
		a.connMu.Lock()
		a.connected = false
		if a.ws == conn {
			a.ws = nil
		}
		a.connMu.Unlock()
		_ = conn.Close()
	}()

	log.Printf("[agent] connected outbound to %s as %s", wsURL, a.state.NodeID)
	conn.SetReadLimit(64 * 1024 * 1024)

	connCtx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()

	// Send initial heartbeat immediately, then periodically
	_ = a.sendHeartbeat()
	go func() {
		ticker := time.NewTicker(a.cfg.HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case <-ticker.C:
				if err := a.sendHeartbeat(); err != nil {
					cancelConn()
					_ = conn.Close()
					return
				}
			}
		}
	}()

	// Cancel read loop cleanly on context cancellation
	go func() {
		<-connCtx.Done()
		_ = conn.Close()
	}()

	for {
		var msg protocol.RPCMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return err
		}
		switch msg.Type {
		case "req":
			go a.handleRPCRequest(connCtx, msg)
		case "event":
			go a.handleRPCEvent(connCtx, msg)
		}
	}
}

func (a *Agent) sendWS(msg protocol.RPCMessage) error {
	a.connMu.RLock()
	conn := a.ws
	a.connMu.RUnlock()
	if conn == nil {
		return errors.New("not connected")
	}
	a.wsWriteMu.Lock()
	defer a.wsWriteMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return conn.WriteJSON(msg)
}

func (a *Agent) sendEvent(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return a.sendWS(protocol.RPCMessage{
		Type:   "event",
		Method: method,
		Params: raw,
	})
}

func (a *Agent) sendHeartbeat() error {
	hb := runtime.CollectHostMetrics(a.cfg.DataDir)
	hb.Capabilities = a.adapter.Capabilities()
	hb.Adapters = a.adapter.Adapters()
	hb.Instances = a.adapter.List()
	a.reportDNSForwarding(hb.Instances)
	probeServices(hb.Instances)
	return a.sendEvent("heartbeat", hb)
}

func (a *Agent) handleRPCRequest(ctx context.Context, msg protocol.RPCMessage) {
	result, err := a.dispatchRPC(ctx, msg.Method, msg.Params)
	resp := protocol.RPCMessage{
		Type:   "res",
		ID:     msg.ID,
		Method: msg.Method,
	}
	if err != nil {
		resp.Error = err.Error()
	} else if result != nil {
		b, merr := json.Marshal(result)
		if merr != nil {
			resp.Error = merr.Error()
		} else {
			resp.Result = b
		}
	}
	_ = a.sendWS(resp)
}

func (a *Agent) dispatchRPC(ctx context.Context, method string, params json.RawMessage) (any, error) {
	// Older workers must reject requests with explicit dependency mappings.
	// They would otherwise silently ignore the new fields and reuse live ports.
	switch method {
	case "backup_commit_dependencies", "backup_commit_model":
		method = "backup_commit"
	case "recovery_dependencies", "recovery_model":
		method = "recovery"
	}
	switch method {
	case "snapshot_instance", "restore_snapshot", "start_instance", "stop_instance", "restart_instance", "delete_instance", "clone_instance", "backup_commit":
		a.lifecycle.Lock()
		defer a.lifecycle.Unlock()
	}
	switch method {
	case "backup_read", "backup_write", "backup_commit", "backup_abort":
		var p protocol.BackupChunk
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		result, err := a.adapter.Backup(method, p)
		if err == nil && method == "backup_commit" {
			go a.sendHeartbeat()
		}
		return result, err

	case "desktop":
		var req struct {
			ID      string
			Seq     uint32
			Event   []int32
			Notepad bool
			Launch  string
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, err
		}
		if req.Notepad {
			return runtime.LaunchDesktopApp(req.ID, "notepad")
		}
		if req.Launch != "" {
			return runtime.LaunchDesktopApp(req.ID, req.Launch)
		}
		return runtime.DesktopRPC(req.ID, req.Seq, req.Event)
	case "create_instance", "create_photo_stack":
		var spec protocol.InstanceSpec
		if err := json.Unmarshal(params, &spec); err != nil {
			return nil, err
		}
		if method == "create_photo_stack" {
			return a.createPhotoStack(ctx, spec)
		}
		info, err := a.adapter.Create(ctx, spec)
		if err == nil {
			go a.sendHeartbeat()
		}
		return info, err

	case "start_instance":
		var p struct {
			InstanceID string `json:"instance_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		info, err := a.adapter.Start(ctx, p.InstanceID)
		if err == nil {
			a.startLANProxies(info)
			go a.sendHeartbeat()
		}
		return info, err

	case "stop_instance":
		var p struct {
			InstanceID string `json:"instance_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if err := a.adapter.CheckServiceConsumers(p.InstanceID); err != nil {
			return nil, err
		}
		a.stopLANProxies(p.InstanceID)
		info, err := a.adapter.Stop(ctx, p.InstanceID)
		if err == nil {
			go a.sendHeartbeat()
		}
		return info, err

	case "restart_instance":
		var p struct {
			InstanceID string `json:"instance_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if err := a.adapter.CheckServiceConsumers(p.InstanceID); err != nil {
			return nil, err
		}
		a.stopLANProxies(p.InstanceID)
		info, err := a.adapter.Restart(ctx, p.InstanceID)
		if err == nil {
			a.startLANProxies(info)
			go a.sendHeartbeat()
		}
		return info, err

	case "delete_instance":
		var p struct {
			InstanceID string `json:"instance_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if err := a.adapter.CheckServiceConsumers(p.InstanceID); err != nil {
			return nil, err
		}
		a.stopLANProxies(p.InstanceID)
		err := a.adapter.Delete(ctx, p.InstanceID)
		if err == nil {
			go a.sendHeartbeat()
		}
		return map[string]bool{"ok": true}, err

	case "clone_instance":
		var p protocol.CloneParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		info, err := a.adapter.Clone(ctx, p.InstanceID, p.NewName)
		if err == nil {
			go a.sendHeartbeat()
		}
		return info, err

	case "recovery":
		var req protocol.RecoveryRequest
		if e := json.Unmarshal(params, &req); e != nil {
			return nil, e
		}
		v, e := a.adapter.Recovery(ctx, req)
		if e == nil && req.Action == "restore" {
			go a.sendHeartbeat()
		}
		return v, e
	case "snapshot_instance":
		var p protocol.SnapshotParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		a.stopLANProxies(p.InstanceID)
		snap, err := a.adapter.Snapshot(ctx, p.InstanceID, p.Name, p.Description)
		if err == nil {
			go a.sendHeartbeat()
		}
		return snap, err

	case "list_snapshots":
		var p struct {
			InstanceID string `json:"instance_id"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.adapter.ListSnapshots(ctx, p.InstanceID)

	case "restore_snapshot":
		var p protocol.RestoreSnapshotParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		a.stopLANProxies(p.InstanceID)
		info, err := a.adapter.RestoreSnapshot(ctx, p.InstanceID, p.SnapshotID)
		if err == nil {
			go a.sendHeartbeat()
		}
		return info, err

	case "get_logs":
		var p protocol.GetLogsParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		logs, err := a.adapter.Logs(ctx, p.InstanceID, p.TailLines)
		if err != nil {
			return nil, err
		}
		return protocol.GetLogsResult{
			InstanceID: p.InstanceID,
			Logs:       logs,
		}, nil

	case "console_open":
		var p protocol.ConsoleOpenParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.openConsoleSession(ctx, p)

	case "http_proxy":
		var p protocol.HTTPProxyRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.handleHTTPProxy(ctx, p)

	case "containers_backends":
		return a.containers.Backends(), nil
	case "containers_images":
		var p struct {
			Backend string `json:"backend"`
		}
		_ = json.Unmarshal(params, &p)
		return a.containers.Images(p.Backend)
	case "containers_pull":
		var p containers.PullRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.Pull(ctx, p)
	case "containers_list":
		return a.containers.List()
	case "containers_run":
		var p containers.RunRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.Run(ctx, p)
	case "containers_start":
		var p containers.IDRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.Start(ctx, p.ID)
	case "containers_stop":
		var p containers.IDRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.Stop(ctx, p.ID)
	case "containers_remove":
		var p containers.IDRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, a.containers.Remove(ctx, p.ID)
	case "containers_logs":
		var p containers.LogsRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		logs, err := a.containers.Logs(p.ID, p.Tail)
		return map[string]string{"logs": logs}, err
	case "containers_volumes":
		return a.containers.Volumes()
	case "containers_volume_create":
		var p containers.VolumeRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.CreateVolume(p.Name)
	case "containers_compose":
		var p containers.ComposeRequest
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return a.containers.Compose(ctx, p)

	default:
		return nil, fmt.Errorf("unknown rpc method: %s", method)
	}
}

func (a *Agent) handleRPCEvent(ctx context.Context, msg protocol.RPCMessage) {
	switch msg.Method {
	case "console_input":
		var p protocol.ConsoleInputParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		a.consoleMu.Lock()
		ch := a.consoles[p.SessionID]
		a.consoleMu.Unlock()
		if ch != nil {
			_ = ch.Write(p.Data)
		}

	case "console_resize":
		var p protocol.ConsoleResizeParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		a.consoleMu.Lock()
		ch := a.consoles[p.SessionID]
		a.consoleMu.Unlock()
		if ch != nil {
			_ = ch.Resize(p.Cols, p.Rows)
		}

	case "console_close":
		var p protocol.ConsoleCloseParams
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return
		}
		a.closeConsole(p.SessionID)
	}
}

func (a *Agent) openConsoleSession(ctx context.Context, p protocol.ConsoleOpenParams) (any, error) {
	handle, err := a.adapter.OpenConsole(ctx, p.InstanceID, p.SessionID, p.Cols, p.Rows)
	if err != nil {
		return nil, err
	}
	a.consoleMu.Lock()
	if prev, ok := a.consoles[p.SessionID]; ok {
		_ = prev.Close()
	}
	a.consoles[p.SessionID] = handle
	a.consoleMu.Unlock()

	go func() {
		defer a.closeConsole(p.SessionID)
		for chunk := range handle.Output() {
			if err := a.sendEvent("console_output", protocol.ConsoleOutputEvent{
				SessionID:  p.SessionID,
				InstanceID: p.InstanceID,
				Data:       chunk,
			}); err != nil {
				return
			}
		}
		_ = a.sendEvent("console_exit", protocol.ConsoleExitEvent{
			SessionID:  p.SessionID,
			InstanceID: p.InstanceID,
			Reason:     "stream ended",
		})
	}()

	return map[string]bool{"ok": true}, nil
}

func (a *Agent) closeConsole(sessionID string) {
	a.consoleMu.Lock()
	h, ok := a.consoles[sessionID]
	if ok {
		delete(a.consoles, sessionID)
	}
	a.consoleMu.Unlock()
	if ok {
		_ = h.Close()
	}
}

func (a *Agent) closeAllConsoles() {
	a.consoleMu.Lock()
	all := a.consoles
	a.consoles = make(map[string]runtime.ConsoleHandle)
	a.consoleMu.Unlock()
	for _, h := range all {
		_ = h.Close()
	}
}

func (a *Agent) errImageNotFound(filename, arch string) error {
	return fmt.Errorf(
		"appliance image %q not found on controller (HTTP 404); build it with ./scripts/build_appliances.sh --arch %s and place the tarball in the controller's --appliance-dir",
		filename, arch,
	)
}

func (a *Agent) fetchImage(ctx context.Context, rawURL, expectedSHA256, arch string) (string, error) {
	if arch == "" {
		arch = goruntime.GOARCH
	}
	normArch := protocol.NormalizeArch(arch)
	resolved := protocol.ResolveImageURL(strings.TrimSpace(rawURL), normArch)

	a.stateMu.RLock()
	ctrlURL := a.state.ControllerURL
	nodeID := a.state.NodeID
	nodeToken := a.state.NodeToken
	a.stateMu.RUnlock()

	isController := false
	downloadURL := resolved
	if strings.HasPrefix(resolved, "controller://") {
		if ctrlURL == "" {
			return "", errors.New("controller URL is not configured; cannot download controller:// image")
		}
		rel := strings.TrimLeft(strings.TrimPrefix(resolved, "controller://"), "/")
		downloadURL = strings.TrimRight(ctrlURL, "/") + "/" + rel
		isController = true
	} else if !strings.HasPrefix(resolved, "http://") && !strings.HasPrefix(resolved, "https://") {
		return "", fmt.Errorf("unsupported image URL scheme: %q", resolved)
	}

	parsed, err := url.Parse(downloadURL)
	if err != nil {
		return "", fmt.Errorf("invalid image URL %q: %w", downloadURL, err)
	}
	filename := filepath.Base(parsed.Path)
	if filename == "" || filename == "." || filename == "/" || strings.Contains(filename, "..") || strings.ContainsAny(filename, `/\`) {
		sum := sha256.Sum256([]byte(downloadURL))
		filename = "image-" + hex.EncodeToString(sum[:8]) + ".tar.gz"
	}

	cacheDir := filepath.Join(a.cfg.DataDir, "cache", "images")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("create image cache dir: %w", err)
	}
	tmpDir := filepath.Join(a.cfg.DataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return "", fmt.Errorf("create agent tmp dir: %w", err)
	}
	cachePath := filepath.Join(cacheDir, filename)

	// Controller credentials and the cluster CA apply only to controller://.
	// Distribution archives use system trust and an independently pinned digest.
	transport := &http.Transport{ResponseHeaderTimeout: 30 * time.Second}
	if isController {
		transport.TLSClientConfig = a.tlsConfig()
	} else if parsed.Scheme == "https" && expectedSHA256 == "" {
		return "", errors.New("external HTTPS images require a SHA-256 digest")
	}
	defer transport.CloseIdleConnections()
	dlClient := &http.Client{Transport: transport, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if isController || len(via) > 5 || next.URL.Scheme != "https" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	// Reuse cached tarball when its SHA-256 matches expectedSHA256 or controller HEAD X-DroidVE-SHA256.
	if info, err := os.Stat(cachePath); err == nil && !info.IsDir() {
		if localSHA, herr := runtime.FileSHA256(cachePath); herr == nil {
			if expectedSHA256 != "" && strings.EqualFold(localSHA, expectedSHA256) {
				log.Printf("[agent] reusing cached image %s (sha256=%s)", filename, localSHA[:12])
				return cachePath, nil
			}
			if expectedSHA256 == "" && isController {
				headReq, rerr := http.NewRequestWithContext(ctx, http.MethodHead, downloadURL, nil)
				if rerr == nil {
					headReq.Header.Set("X-DroidVE-Node-ID", nodeID)
					headReq.Header.Set("X-DroidVE-Node-Token", nodeToken)
					if headResp, derr := dlClient.Do(headReq); derr == nil {
						remoteSHA := strings.TrimSpace(headResp.Header.Get("X-DroidVE-SHA256"))
						status := headResp.StatusCode
						_ = headResp.Body.Close()
						if status == http.StatusNotFound {
							return "", a.errImageNotFound(filename, normArch)
						}
						if status == http.StatusOK && remoteSHA != "" && strings.EqualFold(localSHA, remoteSHA) {
							log.Printf("[agent] reusing cached image %s (verified via controller SHA-256 %s)", filename, localSHA[:12])
							return cachePath, nil
						}
					}
				}
			}
		}
	}

	log.Printf("[agent] downloading appliance image %s from %s", filename, downloadURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	if isController {
		req.Header.Set("X-DroidVE-Node-ID", nodeID)
		req.Header.Set("X-DroidVE-Node-Token", nodeToken)
	}

	resp, err := dlClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download image %q: %w", filename, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", a.errImageNotFound(filename, normArch)
	}
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("download image %q failed (HTTP %d): %s", filename, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	tmpFile, err := os.CreateTemp(tmpDir, "img-*.part")
	if err != nil {
		return "", fmt.Errorf("create temp image file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmpFile, hasher), resp.Body)
	closeErr := tmpFile.Close()
	if err != nil {
		return "", fmt.Errorf("write image %q: %w", filename, err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close temp image %q: %w", filename, closeErr)
	}

	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	headerSHA := strings.TrimSpace(resp.Header.Get("X-DroidVE-SHA256"))
	if headerSHA != "" && !strings.EqualFold(gotSHA, headerSHA) {
		return "", fmt.Errorf("image %q SHA-256 mismatch against X-DroidVE-SHA256: expected %s got %s", filename, headerSHA, gotSHA)
	}
	if expectedSHA256 != "" && !strings.EqualFold(gotSHA, expectedSHA256) {
		return "", fmt.Errorf("image %q SHA-256 mismatch against manifest: expected %s got %s", filename, expectedSHA256, gotSHA)
	}

	if err := os.Rename(tmpPath, cachePath); err != nil {
		return "", fmt.Errorf("store cached image %q: %w", cachePath, err)
	}
	cleanupTmp = false

	log.Printf("[agent] cached appliance image %s (%d bytes, sha256=%s)", filename, written, gotSHA[:12])
	return cachePath, nil
}

func (a *Agent) handleHTTPProxy(ctx context.Context, req protocol.HTTPProxyRequest) (protocol.HTTPProxyResponse, error) {
	if req.Port <= 0 || req.Port > 65535 {
		return protocol.HTTPProxyResponse{}, errors.New("invalid guest port")
	}
	target := fmt.Sprintf("http://127.0.0.1:%d%s", req.Port, req.Path)
	if req.RawQuery != "" {
		target += "?" + req.RawQuery
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, target, bytes.NewReader(req.Body))
	if err != nil {
		return protocol.HTTPProxyResponse{}, err
	}
	for k, vals := range req.Headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}

	// Use the browser-facing authority for links generated by the guest.
	// The TCP destination remains the local guest port.
	if host := httpReq.Header.Get("X-Forwarded-Host"); host != "" {
		httpReq.Host = host
	}
	localClient := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := localClient.Do(httpReq)
	if err != nil {
		return protocol.HTTPProxyResponse{}, fmt.Errorf("guest port %d unreachable: %w", req.Port, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1))
	if len(body) > 32<<20 {
		return protocol.HTTPProxyResponse{}, errors.New("response exceeds 32 MiB RPC limit")
	}
	if err != nil {
		return protocol.HTTPProxyResponse{}, err
	}

	headers := make(map[string][]string, len(resp.Header))
	for k, vals := range resp.Header {
		headers[k] = append([]string(nil), vals...)
	}

	return protocol.HTTPProxyResponse{
		StatusCode: resp.StatusCode,
		Headers:    headers,
		Body:       body,
	}, nil
}

// --- LAN TCP Port Forwarder ---

func (a *Agent) startLANProxies(inst protocol.InstanceInfo) {
	if !a.cfg.EnableLANProxy || len(inst.Ports) == 0 {
		return
	}
	a.stopLANProxies(inst.ID)

	var listeners []io.Closer
	for _, pm := range inst.Ports {
		if pm.LAN <= 0 || pm.Guest <= 0 || pm.LAN == pm.Guest {
			continue
		}
		if pm.Name == "dns" {
			// Publish DNS only as a complete TCP/UDP pair.
			if pm.Protocol != "udp" {
				continue
			}
			paired := false
			for _, other := range inst.Ports {
				if other.Name == "dns" && other.Protocol == "tcp" && other.Guest == pm.Guest && other.LAN == pm.LAN {
					paired = true
					break
				}
			}
			if !paired {
				continue
			}
			udp, tcp, err := listenDNSPair(pm.LAN)
			if err != nil {
				log.Printf("DNS LAN port %d unavailable: %v", pm.LAN, err)
				continue
			}
			listeners = append(listeners, udp, tcp)
			go serveDNSForward(udp, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: pm.Guest})
			go serveTCPForward(tcp, fmt.Sprintf("127.0.0.1:%d", pm.Guest), true)
			continue
		}
		if pm.Protocol == "udp" {
			continue
		}
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", pm.LAN))
		if err != nil {
			log.Printf("[agent] warning: cannot bind LAN port :%d -> 127.0.0.1:%d (%v)", pm.LAN, pm.Guest, err)
			continue
		}
		listeners = append(listeners, ln)
		target := fmt.Sprintf("127.0.0.1:%d", pm.Guest)
		log.Printf("[agent] forwarding LAN :%d -> %s for instance %s", pm.LAN, target, inst.ID)
		go serveTCPForward(ln, target, false)
	}

	if len(listeners) > 0 {
		a.proxyMu.Lock()
		a.lanProxies[inst.ID] = listeners
		a.proxyMu.Unlock()
	}
}

func (a *Agent) stopLANProxies(instID string) {
	a.proxyMu.Lock()
	lns := a.lanProxies[instID]
	delete(a.lanProxies, instID)
	a.proxyMu.Unlock()
	for _, ln := range lns {
		_ = ln.Close()
	}
}

func (a *Agent) closeAllLANProxies() {
	a.proxyMu.Lock()
	all := a.lanProxies
	a.lanProxies = make(map[string][]io.Closer)
	a.proxyMu.Unlock()
	for _, lns := range all {
		for _, ln := range lns {
			_ = ln.Close()
		}
	}
}

func serveTCPForward(ln net.Listener, targetAddr string, dns bool) {
	for {
		client, err := ln.Accept()
		if err != nil {
			return
		}
		if dns {
			peer, ok := client.RemoteAddr().(*net.TCPAddr)
			if !ok || !dnsClientAllowed(peer.IP) {
				client.Close()
				continue
			}
			_ = client.SetDeadline(time.Now().Add(2 * time.Minute))
		}
		go func(c net.Conn) {
			defer c.Close()
			backend, err := net.DialTimeout("tcp", targetAddr, 5*time.Second)
			if err != nil {
				return
			}
			defer backend.Close()
			go func() {
				_, _ = io.Copy(backend, c)
				_ = backend.Close()
			}()
			_, _ = io.Copy(c, backend)
		}(client)
	}
}

// --- Local Status HTTP Server (127.0.0.1:48444 for Android App UI) ---

func (a *Agent) serveLocalStatus(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		a.connMu.RLock()
		conn := a.connected
		appr := a.approved
		lerr := a.lastErr
		a.connMu.RUnlock()

		a.stateMu.RLock()
		st := a.state
		a.stateMu.RUnlock()

		metrics := runtime.CollectHostMetrics(a.cfg.DataDir)
		metrics.Capabilities = a.adapter.Capabilities()
		metrics.Adapters = a.adapter.Adapters()
		metrics.Instances = a.adapter.List()
		a.reportDNSForwarding(metrics.Instances)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"connected":      conn,
			"approved":       appr,
			"node_id":        st.NodeID,
			"node_name":      st.NodeName,
			"controller_url": st.ControllerURL,
			"last_error":     lerr,
			"metrics":        metrics,
			"instances":      metrics.Instances,
		})
	})

	mux.HandleFunc("POST /emergency-stop", func(w http.ResponseWriter, r *http.Request) {
		a.closeAllLANProxies()
		a.adapter.StopAll(r.Context())
		go a.sendHeartbeat()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})

	srv := &http.Server{
		Addr:              a.cfg.StatusAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("[agent] local status endpoint listening on http://%s/status", a.cfg.StatusAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("[agent] warning: local status server stopped: %v", err)
	}
}

func (a *Agent) setStatus(connected, approved bool, lastErr string) {
	a.connMu.Lock()
	a.connected = connected
	a.approved = approved
	a.lastErr = lastErr
	a.connMu.Unlock()
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Listener state is transient and independent of the guest's HTTP health.
func (a *Agent) reportDNSForwarding(items []protocol.InstanceInfo) {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	for i := range items {
		g := &items[i]
		g.DNSForwarding = ""
		if g.Status != "RUNNING" {
			continue
		}
		for _, pm := range g.Ports {
			if pm.Name != "dns" || pm.LAN == 0 {
				continue
			}
			if !a.cfg.EnableLANProxy {
				g.DNSForwarding = "disabled"
				break
			}
			var tcp, udp bool
			for _, l := range a.lanProxies[g.ID] {
				switch listener := l.(type) {
				case *net.UDPConn:
					udp = udp || listener.LocalAddr().(*net.UDPAddr).Port == pm.LAN
				case *net.TCPListener:
					tcp = tcp || listener.Addr().(*net.TCPAddr).Port == pm.LAN
				}
			}
			g.DNSForwarding = "unavailable"
			if tcp && udp {
				g.DNSForwarding = "listening"
			}
			break
		}
	}
}
