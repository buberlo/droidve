package controller_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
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
		srv.Hub().Shutdown()
		ts.Close()
		<-agDone
	}()

	// Wait until node appears online in controller
	nodeID := waitForNodeOnline(t, client, ts.URL, "astra-test")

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
