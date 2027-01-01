package controller_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buberlo/droidve/internal/agent"
	"github.com/buberlo/droidve/internal/controller"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/gorilla/websocket"
)

func TestEndToEndControllerAndAgent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start controller in PlainHTTP mode on httptest.Server
	ctrlDir := t.TempDir()
	srv, err := controller.New(controller.Config{
		DataDir:       ctrlDir,
		AdminPassword: "test-password",
		PlainHTTP:     true,
		DiscoveryPort: 0,
		ApplianceDir:  filepath.Join("..", "..", "..", "appliances"),
		Version:       "0.1.0-test",
	})
	if err != nil {
		t.Fatalf("controller.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Verify Web UI assets are embedded & served
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	htmlBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(htmlBody), "DroidVE") {
		t.Fatalf("unexpected Web UI response: status=%d", resp.StatusCode)
	}

	// 2. Verify unauthenticated API access is rejected
	unauthResp, err := http.Get(ts.URL + "/api/v1/nodes")
	if err != nil {
		t.Fatalf("GET /api/v1/nodes unauth: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthResp.StatusCode)
	}

	// 3. Login with cookie jar
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}

	loginRes := mustJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "test-password",
	}, http.StatusOK)
	if loginRes["authenticated"] != true {
		t.Fatalf("expected authenticated=true, got %+v", loginRes)
	}

	// Also verify Bearer API token works on a cookie-less client
	tokRes := mustJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/auth/tokens", map[string]string{
		"name": "ci-bot",
	}, http.StatusCreated)
	bearerToken := tokRes["token"].(string)
	reqBearer, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/appliances", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+bearerToken)
	bearerResp, err := http.DefaultClient.Do(reqBearer)
	if err != nil || bearerResp.StatusCode != http.StatusOK {
		t.Fatalf("bearer token auth failed: status=%v err=%v", bearerResp.StatusCode, err)
	}
	var appsPayload struct {
		Appliances []protocol.ApplianceManifest `json:"appliances"`
	}
	_ = json.NewDecoder(bearerResp.Body).Decode(&appsPayload)
	bearerResp.Body.Close()
	if len(appsPayload.Appliances) < 3 {
		t.Fatalf("expected at least 3 built-in appliances, got %d", len(appsPayload.Appliances))
	}

	// 4. Create Pairing Ticket with QR SVG
	pairRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/cluster/pairing", map[string]any{
		"require_approval": false,
	}, http.StatusCreated)
	var pair protocol.PairingResponse
	if err := json.Unmarshal(pairRaw, &pair); err != nil {
		t.Fatalf("decode pairing: %v", err)
	}
	if len(pair.Code) != 6 || !strings.HasPrefix(pair.JoinURI, "droidve://join?") || !strings.Contains(pair.QRSVG, "<svg ") {
		t.Fatalf("invalid pairing response: code=%q uri=%q", pair.Code, pair.JoinURI)
	}

	// 5. Start real Agent connecting outbound to controller
	ag, err := agent.New(agent.Config{
		ControllerURL:     ts.URL,
		PairingCode:       pair.Code,
		NodeName:          "astra-test",
		DataDir:           t.TempDir(),
		HeartbeatInterval: 200 * time.Millisecond,
		StatusAddr:        "",
		EnableLANProxy:    false,
	})
	if err != nil {
		t.Fatalf("agent.New: %v", err)
	}
	agDone := make(chan struct{})
	go func() {
		defer close(agDone)
		_ = ag.Run(ctx)
	}()
	defer func() {
		cancel()
		srv.Tunnels().CloseAll()
		srv.Hub().Shutdown()
		ts.Close()
		<-agDone
	}()

	// Wait until node appears online in controller
	nodeID := waitForNodeOnline(t, client, ts.URL, "astra-test")

	// An explicit catalog request must never silently become a generic shell.
	rejected := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances", map[string]any{
		"name": "typo", "appliance": " unknown-catalog-entry ", "start": true,
	}, http.StatusBadRequest)
	if !strings.Contains(string(rejected), "Unknown appliance") {
		t.Fatalf("unexpected catalog rejection: %s", rejected)
	}

	// 6. Create & Start a shell guest instance via REST API
	createRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances", map[string]any{
		"name":    "test-shell",
		"adapter": "host-exec",
		"command": []string{"/bin/sh"},
		"start":   true,
	}, http.StatusCreated)
	var inst protocol.InstanceInfo
	if err := json.Unmarshal(createRaw, &inst); err != nil {
		t.Fatalf("decode instance: %v", err)
	}
	if inst.Status != protocol.StateRunning {
		t.Fatalf("expected RUNNING instance, got %s", inst.Status)
	}

	// 7. Interactive WebSocket Console bridge test
	wsURL := strings.Replace(ts.URL, "http://", "ws://", 1) + "/api/v1/nodes/" + nodeID + "/instances/" + inst.ID + "/console?token=" + url.QueryEscape(bearerToken)
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial console ws: %v", err)
	}
	_ = wsConn.WriteJSON(map[string]any{"type": "input", "data": "echo E2E_CONSOLE_SUCCESS\n"})

	var conBuf strings.Builder
	_ = wsConn.SetReadDeadline(time.Now().Add(4 * time.Second))
	for !strings.Contains(conBuf.String(), "E2E_CONSOLE_SUCCESS") {
		_, msg, err := wsConn.ReadMessage()
		if err != nil {
			t.Fatalf("read console ws: %v (got %q)", err, conBuf.String())
		}
		conBuf.Write(msg)
	}
	wsConn.Close()

	// 8. Logs endpoint
	logsRes := mustJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/logs?tail=50", nil, http.StatusOK)
	if !strings.Contains(logsRes["logs"].(string), "E2E_CONSOLE_SUCCESS") {
		t.Fatalf("expected console output in logs, got %v", logsRes["logs"])
	}

	// 9. HTTP Reverse Proxy tunnel (/proxy/{node}/{id}/{port}/*)
	guestBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Guest-Header", "droidve-ok")
		_, _ = w.Write([]byte("proxied:" + r.URL.Path + "?" + r.URL.RawQuery))
	}))
	defer guestBackend.Close()
	backendURL, _ := url.Parse(guestBackend.URL)
	backendPort, _ := strconv.Atoi(backendURL.Port())

	proxyResp, err := client.Get(ts.URL + "/proxy/" + nodeID + "/" + inst.ID + "/" + strconv.Itoa(backendPort) + "/api/ping?hello=world")
	if err != nil {
		t.Fatalf("GET proxy: %v", err)
	}
	proxyBody, _ := io.ReadAll(proxyResp.Body)
	proxyResp.Body.Close()
	if proxyResp.StatusCode != http.StatusOK || string(proxyBody) != "proxied:/api/ping?hello=world" || proxyResp.Header.Get("X-Guest-Header") != "droidve-ok" {
		t.Fatalf("unexpected proxy response: status=%d header=%q body=%q", proxyResp.StatusCode, proxyResp.Header.Get("X-Guest-Header"), string(proxyBody))
	}

	// 10. Snapshot, List Snapshots, Restore, Clone, Stop, Delete
	snapRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/snapshots", map[string]string{
		"name": "e2e-snap",
	}, http.StatusCreated)
	var snap protocol.SnapshotInfo
	_ = json.Unmarshal(snapRaw, &snap)
	if snap.ID == "" || len(snap.SHA256) != 64 {
		t.Fatalf("invalid snapshot: %+v", snap)
	}

	snapsList := mustJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/snapshots", nil, http.StatusOK)
	if len(snapsList["snapshots"].([]any)) != 1 {
		t.Fatalf("expected 1 snapshot, got %+v", snapsList)
	}

	mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/snapshots/"+snap.ID+"/restore", nil, http.StatusOK)

	cloneRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/clone", map[string]string{
		"new_name": "test-shell-clone",
	}, http.StatusCreated)
	var cloned protocol.InstanceInfo
	_ = json.Unmarshal(cloneRaw, &cloned)
	if cloned.Name != "test-shell-clone" {
		t.Fatalf("unexpected clone: %+v", cloned)
	}

	mustRawRequest(t, client, http.MethodDelete, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+cloned.ID, nil, http.StatusOK)
	mustRawRequest(t, client, http.MethodDelete, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID, nil, http.StatusOK)

	// 11. Verify Tasks drawer API recorded operations
	tasksRes := mustJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/tasks", nil, http.StatusOK)
	if len(tasksRes["tasks"].([]any)) < 5 {
		t.Fatalf("expected multiple recorded cluster tasks, got %d", len(tasksRes["tasks"].([]any)))
	}
}

func TestManualNodeApprovalFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := controller.New(controller.Config{
		DataDir:       t.TempDir(),
		AdminPassword: "secret",
		PlainHTTP:     true,
		DiscoveryPort: 0,
	})
	if err != nil {
		t.Fatalf("controller.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	mustJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"password": "secret",
	}, http.StatusOK)

	// Generate pairing ticket requiring manual admin approval
	pairRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/cluster/pairing", map[string]any{
		"require_approval": true,
	}, http.StatusCreated)
	var pair protocol.PairingResponse
	_ = json.Unmarshal(pairRaw, &pair)

	ag, err := agent.New(agent.Config{
		ControllerURL:     ts.URL,
		PairingCode:       pair.Code,
		NodeName:          "fold7-pending",
		DataDir:           t.TempDir(),
		HeartbeatInterval: 150 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("agent.New: %v", err)
	}
	agDone := make(chan struct{})
	go func() {
		defer close(agDone)
		_ = ag.Run(ctx)
	}()
	defer func() {
		cancel()
		srv.Tunnels().CloseAll()
		srv.Hub().Shutdown()
		ts.Close()
		<-agDone
	}()

	// Wait until node is registered as pending (approved=false)
	var pendingID string
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		nodesRaw := mustRawRequest(t, client, http.MethodGet, ts.URL+"/api/v1/nodes", nil, http.StatusOK)
		var payload struct {
			Nodes []protocol.NodeRecord `json:"nodes"`
		}
		_ = json.Unmarshal(nodesRaw, &payload)
		if len(payload.Nodes) == 1 {
			if payload.Nodes[0].Approved {
				t.Fatalf("expected node to start unapproved")
			}
			pendingID = payload.Nodes[0].ID
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if pendingID == "" {
		t.Fatalf("timed out waiting for pending node registration")
	}

	// Approve node via API -> agent reconnects and comes online
	mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+pendingID+"/approve", nil, http.StatusOK)
	waitForNodeOnline(t, client, ts.URL, "fold7-pending")
}

func TestImageDeliveryAndAgentAutoFetch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	appDir := t.TempDir()
	arch := protocol.NormalizeArch(goruntime.GOARCH)
	imgName := "testapp-debian13-" + arch + ".tar.gz"
	imgPath := filepath.Join(appDir, imgName)
	wantSHA := writeTestTarGz(t, imgPath, map[string]string{
		"etc/droidve-marker": "hello-from-controller-image",
	})

	srv, err := controller.New(controller.Config{
		DataDir:        t.TempDir(),
		AdminPassword:  "imgpass",
		PlainHTTP:      true,
		DiscoveryPort:  0,
		ApplianceDir:   appDir,
		ProxyPortStart: -1,
	})
	if err != nil {
		t.Fatalf("controller.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Unauthenticated request to /api/v1/images must fail with 401
	unauthResp, err := http.Get(ts.URL + "/api/v1/images/" + imgName)
	if err != nil {
		t.Fatalf("GET unauth image: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated image fetch, got %d", unauthResp.StatusCode)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	mustJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"password": "imgpass",
	}, http.StatusOK)

	// Verify GET /api/v1/images lists the tarball with exact SHA-256
	imgsRaw := mustRawRequest(t, client, http.MethodGet, ts.URL+"/api/v1/images", nil, http.StatusOK)
	var imgsPayload struct {
		Images []protocol.ImageInfo `json:"images"`
	}
	if err := json.Unmarshal(imgsRaw, &imgsPayload); err != nil {
		t.Fatalf("decode /api/v1/images: %v", err)
	}
	if len(imgsPayload.Images) != 1 || imgsPayload.Images[0].Filename != imgName || imgsPayload.Images[0].SHA256 != wantSHA {
		t.Fatalf("unexpected images list: %+v", imgsPayload.Images)
	}

	// Verify GET /api/v1/images/{filename} returns Content-Length and X-DroidVE-SHA256
	dlResp, err := client.Get(ts.URL + "/api/v1/images/" + imgName)
	if err != nil {
		t.Fatalf("GET image: %v", err)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || dlResp.Header.Get("X-DroidVE-SHA256") != wantSHA || dlResp.ContentLength != int64(len(dlBody)) {
		t.Fatalf("unexpected image download response: status=%d sha=%q cl=%d len=%d",
			dlResp.StatusCode, dlResp.Header.Get("X-DroidVE-SHA256"), dlResp.ContentLength, len(dlBody))
	}

	// Verify path traversal and invalid extensions are rejected
	for _, bad := range []string{"..%2Fsecret.tar.gz", "passwd.txt", ".hidden.tar.gz"} {
		badResp, err := client.Get(ts.URL + "/api/v1/images/" + bad)
		if err != nil {
			t.Fatalf("GET bad image %q: %v", bad, err)
		}
		badResp.Body.Close()
		if badResp.StatusCode != http.StatusBadRequest && badResp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 400/404 for bad filename %q, got %d", bad, badResp.StatusCode)
		}
	}

	// Pair and connect an agent, then create an instance with controller:///api/v1/images/testapp-debian13-{arch}.tar.gz
	pairRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/cluster/pairing", map[string]any{}, http.StatusCreated)
	var pair protocol.PairingResponse
	_ = json.Unmarshal(pairRaw, &pair)

	agentDir := t.TempDir()
	ag, err := agent.New(agent.Config{
		ControllerURL:     ts.URL,
		PairingCode:       pair.Code,
		NodeName:          "img-worker",
		DataDir:           agentDir,
		HeartbeatInterval: 200 * time.Millisecond,
		StatusAddr:        "",
		EnableLANProxy:    false,
	})
	if err != nil {
		t.Fatalf("agent.New: %v", err)
	}
	agDone := make(chan struct{})
	go func() {
		defer close(agDone)
		_ = ag.Run(ctx)
	}()
	defer func() {
		cancel()
		srv.Tunnels().CloseAll()
		srv.Hub().Shutdown()
		ts.Close()
		<-agDone
	}()

	nodeID := waitForNodeOnline(t, client, ts.URL, "img-worker")

	createRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances", map[string]any{
		"name":          "auto-fetch-guest",
		"adapter":       "host-exec",
		"rootfs_source": "controller:///api/v1/images/testapp-debian13-{arch}.tar.gz",
		"command":       []string{"/bin/sh"},
		"start":         false,
	}, http.StatusCreated)
	var inst protocol.InstanceInfo
	if err := json.Unmarshal(createRaw, &inst); err != nil {
		t.Fatalf("decode instance: %v", err)
	}

	// Verify tarball was cached under <agent-data-dir>/cache/images/<filename>
	cachedPath := filepath.Join(agentDir, "cache", "images", imgName)
	if _, err := os.Stat(cachedPath); err != nil {
		t.Fatalf("expected cached image at %s: %v", cachedPath, err)
	}

	// Verify archive was extracted into instances/<id>/rootfs/
	markerBytes, err := os.ReadFile(filepath.Join(inst.RootfsPath, "etc", "droidve-marker"))
	if err != nil {
		t.Fatalf("expected extracted marker file in rootfs: %v", err)
	}
	if string(markerBytes) != "hello-from-controller-image" {
		t.Fatalf("unexpected extracted marker content: %q", string(markerBytes))
	}

	// Verify missing image returns clear actionable 404 error mentioning build_appliances.sh and --appliance-dir
	missBody, _ := json.Marshal(map[string]any{
		"name":          "missing-img-guest",
		"adapter":       "host-exec",
		"rootfs_source": "controller:///api/v1/images/does-not-exist-{arch}.tar.gz",
		"command":       []string{"/bin/sh"},
	})
	missReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances", bytes.NewReader(missBody))
	missReq.Header.Set("Content-Type", "application/json")
	missResp, err := client.Do(missReq)
	if err != nil {
		t.Fatalf("POST missing image: %v", err)
	}
	missRaw, _ := io.ReadAll(missResp.Body)
	missResp.Body.Close()
	if missResp.StatusCode == http.StatusCreated {
		t.Fatalf("expected error for missing controller image, got 201: %s", string(missRaw))
	}
	if !strings.Contains(string(missRaw), "build_appliances.sh --arch "+arch) || !strings.Contains(string(missRaw), "--appliance-dir") {
		t.Fatalf("expected helpful build_appliances.sh + --appliance-dir error message, got: %s", string(missRaw))
	}
}

func TestDedicatedPerGuestProxyPort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Simulated guest HTTP app (e.g. Gitea / llama.cpp) running at root "/"
	var seenCookie string
	guestBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie = r.Header.Get("Cookie")
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://"+r.Host+"/dashboard", http.StatusFound)
			return
		}
		w.Header().Set("X-App", "gitea-root")
		_, _ = w.Write([]byte("root-proxy:" + r.URL.Path + "?" + r.URL.RawQuery))
	}))
	defer guestBackend.Close()
	backendURL, _ := url.Parse(guestBackend.URL)
	backendPort, _ := strconv.Atoi(backendURL.Port())

	srv, err := controller.New(controller.Config{
		ListenAddr:     "127.0.0.1:0",
		DataDir:        t.TempDir(),
		AdminPassword:  "proxypass",
		PlainHTTP:      true,
		DiscoveryPort:  0,
		ProxyPortStart: 22100,
		ProxyPortEnd:   22150,
	})
	if err != nil {
		t.Fatalf("controller.New: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	mustJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/auth/login", map[string]string{
		"password": "proxypass",
	}, http.StatusOK)

	pairRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/cluster/pairing", map[string]any{}, http.StatusCreated)
	var pair protocol.PairingResponse
	_ = json.Unmarshal(pairRaw, &pair)

	ag, err := agent.New(agent.Config{
		ControllerURL:     ts.URL,
		PairingCode:       pair.Code,
		NodeName:          "proxy-worker",
		DataDir:           t.TempDir(),
		HeartbeatInterval: 200 * time.Millisecond,
		StatusAddr:        "",
		EnableLANProxy:    false,
	})
	if err != nil {
		t.Fatalf("agent.New: %v", err)
	}
	agDone := make(chan struct{})
	go func() {
		defer close(agDone)
		_ = ag.Run(ctx)
	}()
	defer func() {
		cancel()
		srv.Tunnels().CloseAll()
		srv.Hub().Shutdown()
		ts.Close()
		<-agDone
	}()

	nodeID := waitForNodeOnline(t, client, ts.URL, "proxy-worker")

	createRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances", map[string]any{
		"name":    "gitea-proxy-test",
		"adapter": "host-exec",
		"command": []string{"/bin/sh", "-c", "sleep 30"},
		"ports": []map[string]any{
			{"name": "http", "guest": backendPort, "lan": 0},
		},
		"start": true,
	}, http.StatusCreated)
	var inst protocol.InstanceInfo
	if err := json.Unmarshal(createRaw, &inst); err != nil {
		t.Fatalf("decode instance: %v", err)
	}
	svcURL := inst.ServiceURLs["http"]
	if svcURL == "" {
		t.Fatalf("expected service_urls[http] on running instance, got %+v", inst.ServiceURLs)
	}

	// Hit the dedicated per-guest port at root "/" with a guest cookie
	noRedirectClient := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, _ := http.NewRequest(http.MethodGet, strings.TrimRight(svcURL, "/")+"/repo/commits?page=2", nil)
	req.Header.Set("Cookie", "i_like_gitea=abc123; droidve_session=should_be_stripped")
	resp, err := noRedirectClient.Do(req)
	if err != nil {
		t.Fatalf("GET dedicated proxy port %s: %v", svcURL, err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "root-proxy:/repo/commits?page=2" || resp.Header.Get("X-App") != "gitea-root" {
		t.Fatalf("unexpected dedicated port response: status=%d hdr=%q body=%q", resp.StatusCode, resp.Header.Get("X-App"), string(body))
	}
	if !strings.Contains(seenCookie, "i_like_gitea=abc123") || strings.Contains(seenCookie, "droidve_session") {
		t.Fatalf("unexpected forwarded cookie: %q", seenCookie)
	}

	// Verify loopback redirect rewriting keeps browser on the dedicated controller port
	redirResp, err := noRedirectClient.Get(strings.TrimRight(svcURL, "/") + "/redirect")
	if err != nil {
		t.Fatalf("GET dedicated proxy redirect: %v", err)
	}
	redirResp.Body.Close()
	loc := redirResp.Header.Get("Location")
	if redirResp.StatusCode != http.StatusFound || loc != strings.TrimRight(svcURL, "/")+"/dashboard" {
		t.Fatalf("expected Location rewritten to %q, got status=%d loc=%q", strings.TrimRight(svcURL, "/")+"/dashboard", redirResp.StatusCode, loc)
	}

	// Stop the instance and verify service_urls is cleared and dedicated port is closed
	stopRaw := mustRawRequest(t, client, http.MethodPost, ts.URL+"/api/v1/nodes/"+nodeID+"/instances/"+inst.ID+"/stop", nil, http.StatusOK)
	var stopped protocol.InstanceInfo
	_ = json.Unmarshal(stopRaw, &stopped)
	if len(stopped.ServiceURLs) != 0 {
		t.Fatalf("expected no service_urls after stop, got %+v", stopped.ServiceURLs)
	}
	if _, err := noRedirectClient.Get(svcURL); err == nil {
		t.Fatalf("expected dedicated proxy port %s to be closed after stop", svcURL)
	}
}

func writeTestTarGz(t *testing.T, outPath string, files map[string]string) string {
	t.Helper()
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create tar.gz: %v", err)
	}
	h := sha256.New()
	gw := gzip.NewWriter(io.MultiWriter(f, h))
	tw := tar.NewWriter(gw)
	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header: %v", err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("write tar body: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func waitForNodeOnline(t *testing.T, client *http.Client, baseURL, wantName string) string {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		raw := mustRawRequest(t, client, http.MethodGet, baseURL+"/api/v1/nodes", nil, http.StatusOK)
		var payload struct {
			Nodes []protocol.NodeRecord `json:"nodes"`
		}
		_ = json.Unmarshal(raw, &payload)
		for _, n := range payload.Nodes {
			if n.Name == wantName && n.Online && n.Approved {
				return n.ID
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for node %q to come online", wantName)
	return ""
}

func mustRawRequest(t *testing.T, client *http.Client, method, endpoint string, body any, wantStatus int) []byte {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, endpoint, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s expected status %d, got %d: %s", method, endpoint, wantStatus, resp.StatusCode, string(raw))
	}
	return raw
}

func mustJSONRequest(t *testing.T, client *http.Client, method, endpoint string, body any, wantStatus int) map[string]any {
	t.Helper()
	raw := mustRawRequest(t, client, method, endpoint, body, wantStatus)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode json from %s %s: %v (%s)", method, endpoint, err, string(raw))
	}
	return out
}
