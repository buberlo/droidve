package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/gorilla/websocket"
)

const (
	sessionCookieName = "droidve_session"
	maxProxyBodyBytes = 32 * 1024 * 1024
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	CheckOrigin:     controllerOrigin,
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024))
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// --- Auth Handlers ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Username == "" {
		req.Username = "admin"
	}
	if req.Username != "admin" || !s.store.VerifyAdminPassword(req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	tok, err := s.store.CreateSession(req.Username, 24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   !s.cfg.PlainHTTP && r.TLS != nil,
		MaxAge:   86400,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      req.Username,
		"token":         tok,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		_ = s.store.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticateRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  true,
		"username":       user,
		"cluster_name":   s.store.ClusterName(),
		"controller_url": s.PublicURL(r),
		"fingerprint":    s.caFingerprint,
		"version":        s.version,
	})
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Name == "" {
		req.Name = "api-token"
	}
	tok, raw, err := s.store.CreateAPIToken(req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         tok.ID,
		"name":       tok.Name,
		"token":      raw,
		"created_at": tok.CreatedAt,
	})
}

// --- Cluster & Pairing Handlers ---

func (s *Server) handleClusterResources(w http.ResponseWriter, r *http.Request) {
	nodes := s.store.ListNodes()
	s.decorateNodes(r, nodes)
	var (
		nodesOnline   int
		nodesPending  int
		guestsTotal   int
		guestsRunning int
		ramTotalMB    int
		ramUsedMB     int
		diskFreeMB    int
	)
	for _, n := range nodes {
		if !n.Approved {
			nodesPending++
		}
		if n.Online {
			nodesOnline++
			ramTotalMB += n.RAMTotalMB
			ramUsedMB += n.RAMUsedMB
			diskFreeMB += n.DiskFreeMB
		}
		for _, inst := range n.Instances {
			guestsTotal++
			if inst.Status == protocol.StateRunning {
				guestsRunning++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"cluster_name":   s.store.ClusterName(),
		"controller_url": s.PublicURL(r),
		"fingerprint":    s.caFingerprint,
		"version":        s.version,
		"summary": map[string]any{
			"nodes_total":    len(nodes),
			"nodes_online":   nodesOnline,
			"nodes_pending":  nodesPending,
			"guests_total":   guestsTotal,
			"guests_running": guestsRunning,
			"ram_total_mb":   ramTotalMB,
			"ram_used_mb":    ramUsedMB,
			"disk_free_mb":   diskFreeMB,
			"appliances":     len(s.appliances()),
		},
		"nodes": nodes,
	})
}

func (s *Server) handleCreatePairing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RequireApproval bool `json:"require_approval"`
		TTLSeconds      int  `json:"ttl_seconds"`
	}
	_ = decodeJSON(r, &req)
	ttl := 10 * time.Minute
	if req.TTLSeconds > 0 && req.TTLSeconds <= 3600 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
	}

	code, token, expires, err := s.store.CreatePairingTicket(ttl, req.RequireApproval)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ctrlURL := s.PublicURL(r)
	q := url.Values{}
	q.Set("url", ctrlURL)
	q.Set("code", code)
	q.Set("token", token)
	if s.caFingerprint != "" {
		q.Set("fp", s.caFingerprint)
	}
	joinURI := "droidve://join?" + q.Encode()

	qrSVG, err := crypto.GenerateQRSVG(joinURI)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("qr generation failed: %v", err))
		return
	}

	writeJSON(w, http.StatusCreated, protocol.PairingResponse{
		Code:            code,
		Token:           token,
		ControllerURL:   ctrlURL,
		Fingerprint:     s.caFingerprint,
		JoinURI:         joinURI,
		QRSVG:           qrSVG,
		RequireApproval: req.RequireApproval,
		ExpiresAt:       expires,
	})
}

func (s *Server) handleClusterJoin(w http.ResponseWriter, r *http.Request) {
	var req protocol.JoinRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.PairingCode = strings.TrimSpace(req.PairingCode)
	if req.PairingCode == "" {
		writeError(w, http.StatusBadRequest, "pairing_code is required")
		return
	}

	ticket, valid, err := s.store.ConsumePairingTicket(req.PairingCode, strings.TrimSpace(req.Token))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !valid {
		writeError(w, http.StatusUnauthorized, "invalid or expired pairing code")
		return
	}

	approved := !ticket.RequireApproval
	node, rawToken, err := s.store.RegisterNode(req, approved)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	task := s.store.StartTask(node.ID, node.Name, "", "node_join", "agent")
	statusStr := "approved"
	if !approved {
		statusStr = "pending"
		s.store.FinishTask(task.ID, "ok", "joined cluster (awaiting approval)")
	} else {
		s.store.FinishTask(task.ID, "ok", "joined cluster")
	}

	writeJSON(w, http.StatusCreated, protocol.JoinResponse{
		NodeID:    node.ID,
		NodeName:  node.Name,
		NodeToken: rawToken,
		Approved:  approved,
		Status:    statusStr,
	})
}

// --- Nodes & Appliances Handlers ---

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes := s.store.ListNodes()
	s.decorateNodes(r, nodes)
	writeJSON(w, http.StatusOK, map[string]any{
		"nodes": nodes,
	})
}

func (s *Server) handleApproveNode(w http.ResponseWriter, r *http.Request) {
	nodeKey := r.PathValue("node")
	node, ok := s.store.GetNode(nodeKey)
	if !ok {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}
	updated, err := s.store.ApproveNode(node.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(updated.ID, updated.Name, "", "node_approve", user)
	s.store.FinishTask(task.ID, "ok", "node approved")
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	nodeKey := r.PathValue("node")
	node, ok := s.store.GetNode(nodeKey)
	if !ok {
		writeError(w, http.StatusNotFound, "node not found")
		return
	}
	s.tunnels.RemoveNode(node.ID)
	s.hub.Disconnect(node.ID)
	if err := s.store.DeleteNode(node.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, "", "node_delete", user)
	s.store.FinishTask(task.ID, "ok", "node removed")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListAppliances(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"appliances": s.appliances(),
	})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks": s.store.ListTasks(limit),
	})
}

// --- Agent WebSocket Handler ---

func (s *Server) handleAgentWS(w http.ResponseWriter, r *http.Request) {
	nodeID := strings.TrimSpace(r.Header.Get("X-DroidVE-Node-ID"))
	if nodeID == "" {
		nodeID = strings.TrimSpace(r.URL.Query().Get("node_id"))
	}
	token := strings.TrimSpace(r.Header.Get("X-DroidVE-Node-Token"))
	if token == "" {
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}

	node, ok := s.store.AuthenticateNode(nodeID, token)
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid node credentials")
		return
	}
	if !node.Approved {
		writeError(w, http.StatusForbidden, "node awaiting admin approval")
		return
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.hub.ServeAgent(node.ID, conn)
}

// --- Instance Management Handlers ---

func (s *Server) resolveNode(w http.ResponseWriter, r *http.Request) (*protocol.NodeRecord, bool) {
	nodeKey := r.PathValue("node")
	node, ok := s.store.GetNode(nodeKey)
	if !ok {
		writeError(w, http.StatusNotFound, "node not found")
		return nil, false
	}
	return node, true
}

func (s *Server) handleListInstances(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	for i := range node.Instances {
		s.decorateInstance(r, node.ID, &node.Instances[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"node_id":   node.ID,
		"instances": node.Instances,
	})
}

func (s *Server) handleGetInstance(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	for _, inst := range node.Instances {
		if inst.ID == id {
			s.decorateInstance(r, node.ID, &inst)
			writeJSON(w, http.StatusOK, inst)
			return
		}
	}
	writeError(w, http.StatusNotFound, "instance not found")
}

func (s *Server) handleCreateInstance(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}

	var req struct {
		PhotoStack      bool                   `json:"photo_stack"`
		ID              string                 `json:"id"`
		Name            string                 `json:"name"`
		Appliance       string                 `json:"appliance"`
		Adapter         string                 `json:"adapter"`
		Arch            string                 `json:"arch"`
		Fakeroot        *bool                  `json:"fakeroot"`
		RootfsSource    string                 `json:"rootfs_source"`
		RootfsSHA256    string                 `json:"rootfs_sha256"`
		Command         []string               `json:"command"`
		Env             map[string]string      `json:"env"`
		WorkDir         string                 `json:"workdir"`
		Ports           []protocol.PortMapping `json:"ports"`
		Volumes         []protocol.VolumeSpec  `json:"volumes"`
		MemoryTargetMiB int                    `json:"memory_target_mib"`
		Start           bool                   `json:"start"`
		AutoStart       bool                   `json:"auto_start"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	spec := protocol.InstanceSpec{
		ID:              req.ID,
		Name:            strings.TrimSpace(req.Name),
		Appliance:       strings.TrimSpace(req.Appliance),
		Adapter:         strings.TrimSpace(req.Adapter),
		Arch:            strings.TrimSpace(req.Arch),
		Fakeroot:        req.Fakeroot,
		RootfsSource:    strings.TrimSpace(req.RootfsSource),
		RootfsSHA256:    strings.TrimSpace(req.RootfsSHA256),
		Command:         req.Command,
		Env:             req.Env,
		WorkDir:         req.WorkDir,
		Ports:           req.Ports,
		Volumes:         req.Volumes,
		MemoryTargetMiB: req.MemoryTargetMiB,
		AutoStart:       req.AutoStart,
		CreatedAt:       time.Now().UTC(),
	}

	targetArch := protocol.NormalizeArch(node.Arch)
	if spec.Arch != "" {
		targetArch = protocol.NormalizeArch(spec.Arch)
	}

	// Merge appliance defaults when deploying from catalog.
	if spec.Appliance != "" {
		app, found := s.findAppliance(spec.Appliance)
		if !found {
			writeError(w, http.StatusBadRequest, "Unknown appliance. Refresh the catalog and select an available application.")
			return
		}
		if spec.Name == "" {
			spec.Name = fmt.Sprintf("%s-%s", app.Metadata.Name, crypto.RandomHex(2))
		}
		if spec.Adapter == "" {
			spec.Adapter = app.Runtime.Adapter
		}
		if spec.Arch == "" {
			if node.Arch != "" {
				spec.Arch = protocol.NormalizeArch(node.Arch)
			} else if app.Runtime.Arch != "" {
				spec.Arch = protocol.NormalizeArch(app.Runtime.Arch)
			}
		}
		if spec.Fakeroot == nil {
			spec.Fakeroot = app.EffectiveFakeroot()
		}
		if spec.RootfsSource == "" {
			if app.Image.URL != "" {
				spec.RootfsSource = app.Image.URL
			} else if app.Image.Local != "" {
				spec.RootfsSource = app.Image.Local
			}
		}
		if spec.RootfsSHA256 == "" && app.Image.SHA256 != "" {
			spec.RootfsSHA256 = app.Image.SHA256
		}
		if len(spec.Command) == 0 {
			spec.Command = append([]string(nil), app.Start.Command...)
		}
		if len(app.Start.Env) > 0 {
			merged := make(map[string]string, len(app.Start.Env)+len(spec.Env))
			for k, v := range app.Start.Env {
				merged[k] = v
			}
			for k, v := range spec.Env {
				merged[k] = v
			}
			spec.Env = merged
		}
		if spec.WorkDir == "" {
			spec.WorkDir = app.Start.WorkDir
		}
		if len(spec.Ports) == 0 {
			spec.Ports = append([]protocol.PortMapping(nil), app.Ports...)
		}
		if len(spec.Volumes) == 0 {
			spec.Volumes = append([]protocol.VolumeSpec(nil), app.Volumes...)
		}
		if spec.MemoryTargetMiB == 0 {
			spec.MemoryTargetMiB = app.Resources.MemoryTargetMiB
		}
	}

	if spec.Appliance == "llama-cpp" || spec.Appliance == "gitea" {
		if len(spec.Ports) != 1 || spec.Ports[0].Guest < 1024 || spec.Ports[0].Guest > 65535 {
			writeError(w, 400, "Choose one valid guest port")
			return
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		key := "LLAMA_PORT"
		if spec.Appliance == "gitea" {
			initial := spec.Env["DVE_INITIAL_PASSWORD"]
			if len(initial) < 16 || len(initial) > 128 || strings.ContainsAny(initial, "\n\r\x00") || len(spec.Command) != 1 || spec.Command[0] != "/opt/gitea/start-gitea.sh" || spec.Ports[0].LAN != 0 {
				writeError(w, 400, "Gitea requires a 16–128 byte administrator password, the built-in launcher and no raw LAN forwarding")
				return
			}
			key = "GITEA_HTTP_PORT"
		}
		spec.Env[key] = strconv.Itoa(spec.Ports[0].Guest)
	}
	if pkg, known := protocol.ServicePackages[spec.Appliance]; known {
		if len(spec.Ports) != 1 || spec.Ports[0].Guest < 1024 || spec.Ports[0].Guest > 65535 || spec.Ports[0].LAN != 0 {
			writeError(w, 400, "This package requires a dedicated guest port and no raw LAN forwarding")
			return
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		spec.Env["DVE_HTTP_PORT"] = strconv.Itoa(spec.Ports[0].Guest)
		if pkg.Transport == "tcp" {
			spec.Ports[0].Name = pkg.ID
			spec.Ports[0].Protocol = "tcp"
		}
		if spec.Appliance == "adguardhome" || spec.Appliance == "pihole" {
			dns := spec.Ports[0].Guest + 2151
			if dns > 65535 {
				writeError(w, 400, "Choose a lower HTTP port")
				return
			}
			lan, _ := strconv.Atoi(spec.Env["DVE_DNS_LAN"])
			if lan != 0 && (lan < 1024 || lan >= 65536 || lan == dns || lan == spec.Ports[0].Guest) {
				writeError(w, 400, "Invalid DNS LAN port")
				return
			}
			spec.Env["DVE_DNS_PORT"] = strconv.Itoa(dns)
			spec.Ports = append(spec.Ports, protocol.PortMapping{Name: "dns", Protocol: "udp", Guest: dns, LAN: lan}, protocol.PortMapping{Name: "dns", Protocol: "tcp", Guest: dns, LAN: lan})
		}
	}
	if spec.Arch == "" {
		spec.Arch = targetArch
	} else {
		spec.Arch = protocol.NormalizeArch(spec.Arch)
	}
	if spec.RootfsSource != "" {
		spec.RootfsSource = protocol.ResolveImageURL(spec.RootfsSource, spec.Arch)
	}

	if spec.Name == "" {
		spec.Name = "guest-" + crypto.RandomHex(2)
	}
	if spec.ID == "" {
		spec.ID = "vm-" + crypto.RandomHex(4)
	}
	if len(spec.Command) == 0 {
		spec.Command = []string{"/bin/sh", "-i"}
	}

	method := "create_instance"
	if req.PhotoStack {
		if spec.Appliance != "immich" || !req.Start {
			writeError(w, 400, "Automatic database setup requires starting Immich")
			return
		}
		method = "create_photo_stack"
	}
	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, spec.ID, "create_instance", user)

	installTimeout := 10 * time.Minute
	if _, ok := protocol.ServicePackages[spec.Appliance]; ok {
		installTimeout = time.Hour
	}
	if filename, ok := controllerImageFilename(spec.RootfsSource); ok {
		if _, _, present := s.locateImage(filename); !present {
			if _, err := s.lookupImageDownload(filename); err == nil {
				installTimeout = 30 * time.Minute
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), installTimeout)
	defer cancel()

	if err := s.ensureRootfsImage(ctx, spec.RootfsSource); err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var inst protocol.InstanceInfo
	if err := s.hub.Call(ctx, node.ID, method, spec, &inst); err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeRPCError(w, err)
		return
	}
	s.store.UpsertNodeInstance(node.ID, inst)

	if req.Start {
		var started protocol.InstanceInfo
		if err := s.hub.Call(ctx, node.ID, "start_instance", map[string]string{"instance_id": inst.ID}, &started); err != nil {
			s.store.FinishTask(task.ID, "error", "created, start failed: "+err.Error())
			writeJSON(w, http.StatusCreated, map[string]any{
				"instance":    inst,
				"start_error": err.Error(),
			})
			return
		}
		inst = started
		s.store.UpsertNodeInstance(node.ID, inst)
	}

	s.tunnels.SyncInstance(node.ID, inst)
	s.decorateInstance(r, node.ID, &inst)
	s.store.FinishTask(task.ID, "ok", fmt.Sprintf("created %s (%s)", inst.Name, inst.Status))
	writeJSON(w, http.StatusCreated, inst)
}

func (s *Server) handleInstanceAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		node, ok := s.resolveNode(w, r)
		if !ok {
			return
		}
		instID := r.PathValue("id")
		user, _ := s.authenticateRequest(r)
		task := s.store.StartTask(node.ID, node.Name, instID, action, user)

		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()

		var inst protocol.InstanceInfo
		err := s.hub.Call(ctx, node.ID, action, map[string]string{"instance_id": instID}, &inst)
		if err != nil {
			s.store.FinishTask(task.ID, "error", err.Error())
			writeRPCError(w, err)
			return
		}
		s.store.UpsertNodeInstance(node.ID, inst)
		s.tunnels.SyncInstance(node.ID, inst)
		s.decorateInstance(r, node.ID, &inst)
		s.store.FinishTask(task.ID, "ok", string(inst.Status))
		writeJSON(w, http.StatusOK, inst)
	}
}

func (s *Server) handleDeleteInstance(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, instID, "delete_instance", user)

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	if err := s.hub.Call(ctx, node.ID, "delete_instance", map[string]string{"instance_id": instID}, nil); err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeRPCError(w, err)
		return
	}
	s.tunnels.RemoveInstance(node.ID, instID)
	s.store.RemoveNodeInstance(node.ID, instID)
	s.store.FinishTask(task.ID, "ok", "deleted")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCloneInstance(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	var req struct {
		NewName string `json:"new_name"`
	}
	_ = decodeJSON(r, &req)

	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, instID, "clone_instance", user)

	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	var cloned protocol.InstanceInfo
	err := s.hub.Call(ctx, node.ID, "clone_instance", protocol.CloneParams{
		InstanceID: instID,
		NewName:    strings.TrimSpace(req.NewName),
	}, &cloned)
	if err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeRPCError(w, err)
		return
	}
	s.store.UpsertNodeInstance(node.ID, cloned)
	s.store.FinishTask(task.ID, "ok", "cloned to "+cloned.Name)
	writeJSON(w, http.StatusCreated, cloned)
}

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	var snaps []protocol.SnapshotInfo
	if err := s.hub.Call(ctx, node.ID, "list_snapshots", map[string]string{"instance_id": instID}, &snaps); err != nil {
		writeRPCError(w, err)
		return
	}
	if snaps == nil {
		snaps = []protocol.SnapshotInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func (s *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	_ = decodeJSON(r, &req)
	if strings.TrimSpace(req.Name) == "" {
		req.Name = "snap-" + time.Now().UTC().Format("20060102-150405")
	}

	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, instID, "snapshot_instance", user)

	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	var snap protocol.SnapshotInfo
	err := s.hub.Call(ctx, node.ID, "snapshot_instance", protocol.SnapshotParams{
		InstanceID:  instID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
	}, &snap)
	if err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeRPCError(w, err)
		return
	}
	s.store.FinishTask(task.ID, "ok", fmt.Sprintf("snapshot %s (%d bytes)", snap.Name, snap.SizeBytes))
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleRestoreSnapshot(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	snapID := r.PathValue("snap")

	user, _ := s.authenticateRequest(r)
	task := s.store.StartTask(node.ID, node.Name, instID, "restore_snapshot", user)

	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	var inst protocol.InstanceInfo
	err := s.hub.Call(ctx, node.ID, "restore_snapshot", protocol.RestoreSnapshotParams{
		InstanceID: instID,
		SnapshotID: snapID,
	}, &inst)
	if err != nil {
		s.store.FinishTask(task.ID, "error", err.Error())
		writeRPCError(w, err)
		return
	}
	s.store.UpsertNodeInstance(node.ID, inst)
	s.tunnels.SyncInstance(node.ID, inst)
	s.decorateInstance(r, node.ID, &inst)
	s.store.FinishTask(task.ID, "ok", "restored "+snapID)
	writeJSON(w, http.StatusOK, inst)
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	tail := 200
	if q := r.URL.Query().Get("tail"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			tail = n
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var res protocol.GetLogsResult
	if err := s.hub.Call(ctx, node.ID, "get_logs", protocol.GetLogsParams{
		InstanceID: instID,
		TailLines:  tail,
	}, &res); err != nil {
		writeRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- Interactive Console WebSocket Bridge ---

func (s *Server) handleConsoleWS(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	if !s.hub.IsOnline(node.ID) {
		writeError(w, http.StatusBadGateway, "node is offline")
		return
	}

	browserWS, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer browserWS.Close()
	defer watchConsole(r, browserWS)()

	sessionID := "con-" + crypto.RandomHex(8)
	outCh := s.hub.RegisterConsole(sessionID)
	defer s.hub.UnregisterConsole(sessionID)

	openCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	err = s.hub.Call(openCtx, node.ID, "console_open", protocol.ConsoleOpenParams{
		SessionID:  sessionID,
		InstanceID: instID,
		Cols:       120,
		Rows:       34,
	}, nil)
	cancel()
	if err != nil {
		_ = browserWS.WriteMessage(websocket.TextMessage, []byte("\r\n[DroidVE Console Error: "+err.Error()+"]\r\n"))
		return
	}
	defer func() {
		_ = s.hub.SendEvent(node.ID, "console_close", protocol.ConsoleCloseParams{SessionID: sessionID})
	}()

	done := make(chan struct{})
	// Pump agent PTY output -> browser WS
	go func() {
		defer close(done)
		for frame := range outCh {
			if frame.Closed {
				if frame.Reason != "" {
					_ = browserWS.WriteMessage(websocket.TextMessage, []byte("\r\n[Console closed: "+frame.Reason+"]\r\n"))
				}
				return
			}
			if len(frame.Data) > 0 {
				if err := browserWS.WriteMessage(websocket.TextMessage, frame.Data); err != nil {
					return
				}
			}
		}
	}()

	// Pump browser WS input -> agent PTY
	for {
		msgType, data, err := browserWS.ReadMessage()
		if err != nil {
			return
		}
		if msgType == websocket.TextMessage && len(data) > 0 && data[0] == '{' {
			var ctrl struct {
				Type string `json:"type"`
				Data string `json:"data"`
				Cols uint16 `json:"cols"`
				Rows uint16 `json:"rows"`
			}
			if err := json.Unmarshal(data, &ctrl); err == nil && ctrl.Type != "" {
				switch ctrl.Type {
				case "resize":
					_ = s.hub.SendEvent(node.ID, "console_resize", protocol.ConsoleResizeParams{
						SessionID: sessionID,
						Cols:      ctrl.Cols,
						Rows:      ctrl.Rows,
					})
					continue
				case "input":
					_ = s.hub.SendEvent(node.ID, "console_input", protocol.ConsoleInputParams{
						SessionID: sessionID,
						Data:      []byte(ctrl.Data),
					})
					continue
				}
			}
		}
		_ = s.hub.SendEvent(node.ID, "console_input", protocol.ConsoleInputParams{
			SessionID: sessionID,
			Data:      data,
		})
	}
}

// --- Reverse Proxy Tunnel (/proxy/{node}/{id}/{port}/{path...}) ---

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	instID := r.PathValue("id")
	portStr := r.PathValue("port")
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		writeError(w, http.StatusBadRequest, "invalid port")
		return
	}

	subPath := r.PathValue("path")
	if !strings.HasPrefix(subPath, "/") {
		subPath = "/" + subPath
	}

	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxProxyBodyBytes+1))
		if len(body) > maxProxyBodyBytes {
			http.Error(w, "request exceeds 32 MiB RPC limit", http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "failed reading request body")
			return
		}
	}

	fwdHeaders := make(map[string][]string)
	for k, vals := range r.Header {
		switch strings.ToLower(k) {
		case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade", "cookie", "authorization":
			continue
		default:
			fwdHeaders[k] = append([]string(nil), vals...)
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	var proxyRes protocol.HTTPProxyResponse
	err = s.hub.Call(ctx, node.ID, "http_proxy", protocol.HTTPProxyRequest{
		InstanceID: instID,
		Port:       port,
		Method:     r.Method,
		Path:       subPath,
		RawQuery:   r.URL.RawQuery,
		Headers:    fwdHeaders,
		Body:       body,
	}, &proxyRes)
	if err != nil {
		writeRPCError(w, err)
		return
	}

	prefix := fmt.Sprintf("/proxy/%s/%s/%d", node.ID, instID, port)
	for k, vals := range proxyRes.Headers {
		lk := strings.ToLower(k)
		if lk == "transfer-encoding" || lk == "connection" || lk == "content-length" {
			continue
		}
		for _, v := range vals {
			if lk == "set-cookie" && !guestCookie(v) {
				continue
			}
			if lk == "location" && strings.HasPrefix(v, "/") && !strings.HasPrefix(v, prefix) {
				v = prefix + v
			}
			w.Header().Add(k, v)
		}
	}
	if proxyRes.StatusCode == 0 {
		proxyRes.StatusCode = http.StatusOK
	}
	w.WriteHeader(proxyRes.StatusCode)
	_, _ = w.Write(proxyRes.Body)
}

func writeRPCError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNodeOffline):
		writeError(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, ErrRPCTimeout):
		writeError(w, http.StatusGatewayTimeout, err.Error())
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) handleDesktop(w http.ResponseWriter, r *http.Request) {
	node, ok := s.resolveNode(w, r)
	if !ok {
		return
	}
	if r.Header.Get("Origin") != "https://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
		writeError(w, 403, "Use the HTTPS dashboard")
		return
	}
	var p struct {
		ID      string
		Seq     uint32
		Event   []int32
		Notepad bool
		Launch  string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p) != nil {
		writeError(w, 400, "Invalid screen request")
		return
	}
	p.ID = r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var res json.RawMessage
	if err := s.hub.Call(ctx, node.ID, "desktop", p, &res); err != nil {
		writeRPCError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, res)
}

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.store.APITokenList())
}
func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	ok, err := s.store.RevokeAPIToken(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Cannot persist token revocation")
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "Unknown API token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
