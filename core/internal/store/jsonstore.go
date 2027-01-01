package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
)

const maxStoredTasks = 200

// Session represents an authenticated Web UI session.
type Session struct {
	TokenHash string    `json:"token_hash"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// APIToken represents a Bearer token for automation / CLI.
type APIToken struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	TokenHash string    `json:"token_hash"`
	CreatedAt time.Time `json:"created_at"`
}

// PairingTicket is a short-lived onboarding ticket.
type PairingTicket struct {
	Code            string    `json:"code"`
	TokenHash       string    `json:"token_hash"`
	RequireApproval bool      `json:"require_approval"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	Used            bool      `json:"used"`
}

// State is the persisted controller state JSON structure.
type State struct {
	ClusterName       string                          `json:"cluster_name"`
	AdminPasswordHash string                          `json:"admin_password_hash"`
	Nodes             map[string]*protocol.NodeRecord `json:"nodes"`
	NodeTokens        map[string]string               `json:"node_tokens"`
	Sessions          map[string]Session              `json:"sessions"`
	APITokens         map[string]APIToken             `json:"api_tokens"`
	PairingTickets    map[string]PairingTicket        `json:"pairing_tickets"`
	Tasks             []protocol.TaskRecord           `json:"tasks"`
}

// Store provides thread-safe, atomic JSON persistence on disk.
type Store struct {
	mu   sync.RWMutex
	path string
	data State
}

// DecodeState validates persisted settings before startup or archive activation.
func DecodeState(raw []byte, state *State) bool {
	if !protocol.CompatibleSettings(raw, state) {
		return false
	}
	for _, node := range state.Nodes {
		if node == nil {
			return false
		}
	}
	return true
}

// Open loads or initializes the atomic JSON state store at dataDir/state.json.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "state.json")
	s := &Store{
		path: path,
		data: State{
			ClusterName:    "DroidVE Cluster",
			Nodes:          make(map[string]*protocol.NodeRecord),
			NodeTokens:     make(map[string]string),
			Sessions:       make(map[string]Session),
			APITokens:      make(map[string]APIToken),
			PairingTickets: make(map[string]PairingTicket),
			Tasks:          []protocol.TaskRecord{},
		},
	}

	raw, err := os.ReadFile(path)
	if err == nil {
		if !DecodeState(raw, &s.data) {
			return nil, fmt.Errorf("unsupported or invalid state.json")
		}
		if s.data.Nodes == nil {
			s.data.Nodes = make(map[string]*protocol.NodeRecord)
		}
		if s.data.NodeTokens == nil {
			s.data.NodeTokens = make(map[string]string)
		}
		if s.data.Sessions == nil {
			s.data.Sessions = make(map[string]Session)
		}
		if s.data.APITokens == nil {
			s.data.APITokens = make(map[string]APIToken)
		}
		if s.data.PairingTickets == nil {
			s.data.PairingTickets = make(map[string]PairingTicket)
		}
		if s.data.ClusterName == "" {
			s.data.ClusterName = "DroidVE Cluster"
		}
		// On restart, nodes start offline until they reconnect.
		for _, n := range s.data.Nodes {
			n.Online = false
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read state.json: %w", err)
	}

	return s, nil
}

func (s *Store) persistLocked() error {
	payload, err := json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.path + ".tmp." + crypto.RandomHex(4)
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(payload); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, s.path)
}

func (s *Store) ClusterName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ClusterName
}

// EnsureAdminPassword sets or verifies the admin password. Returns (generatedPassword, generated).
func (s *Store) EnsureAdminPassword(provided string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if provided != "" {
		s.data.AdminPasswordHash = crypto.HashPassword(provided)
		return provided, false, s.persistLocked()
	}
	if s.data.AdminPasswordHash != "" {
		return "", false, nil
	}
	gen := crypto.RandomHex(10)
	s.data.AdminPasswordHash = crypto.HashPassword(gen)
	return gen, true, s.persistLocked()
}

// VerifyAdminPassword checks the password against the stored hash.
func (s *Store) VerifyAdminPassword(password string) bool {
	s.mu.RLock()
	hash := s.data.AdminPasswordHash
	s.mu.RUnlock()
	return crypto.VerifyPassword(password, hash)
}

// CreateSession creates a new session and returns the raw session token.
func (s *Store) CreateSession(username string, ttl time.Duration) (string, error) {
	raw := crypto.RandomHex(24)
	hash := crypto.HashToken(raw)
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	// Prune expired sessions opportunistically.
	for k, sess := range s.data.Sessions {
		if now.After(sess.ExpiresAt) {
			delete(s.data.Sessions, k)
		}
	}
	s.data.Sessions[hash] = Session{
		TokenHash: hash,
		Username:  username,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}
	return raw, s.persistLocked()
}

// ValidateSession returns the username if the raw session token is valid.
func (s *Store) ValidateSession(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	hash := crypto.HashToken(raw)
	s.mu.RLock()
	sess, ok := s.data.Sessions[hash]
	s.mu.RUnlock()
	if !ok || time.Now().UTC().After(sess.ExpiresAt) {
		return "", false
	}
	return sess.Username, true
}

// DeleteSession invalidates a session token.
func (s *Store) DeleteSession(raw string) error {
	if raw == "" {
		return nil
	}
	hash := crypto.HashToken(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data.Sessions, hash)
	return s.persistLocked()
}

// CreateAPIToken creates a persistent Bearer token and returns its raw value.
func (s *Store) CreateAPIToken(name string) (APIToken, string, error) {
	raw := "dve_" + crypto.RandomHex(24)
	hash := crypto.HashToken(raw)
	tok := APIToken{
		ID:        crypto.RandomHex(6),
		Name:      name,
		TokenHash: hash,
		CreatedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.APITokens[hash] = tok
	return tok, raw, s.persistLocked()
}

// ValidateAPIToken checks a raw Bearer token (either API token or session token).
func (s *Store) ValidateAPIToken(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	hash := crypto.HashToken(raw)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if tok, ok := s.data.APITokens[hash]; ok {
		return "token:" + tok.Name, true
	}
	if sess, ok := s.data.Sessions[hash]; ok && time.Now().UTC().Before(sess.ExpiresAt) {
		return sess.Username, true
	}
	return "", false
}

// CreatePairingTicket issues a new 6-digit pairing code and pairing token.
func (s *Store) CreatePairingTicket(ttl time.Duration, requireApproval bool) (code string, token string, expires time.Time, err error) {
	code = crypto.RandomPairingCode()
	token = crypto.RandomHex(16)
	now := time.Now().UTC()
	expires = now.Add(ttl)

	s.mu.Lock()
	defer s.mu.Unlock()
	for k, t := range s.data.PairingTickets {
		if now.After(t.ExpiresAt) || t.Used {
			delete(s.data.PairingTickets, k)
		}
	}
	s.data.PairingTickets[code] = PairingTicket{
		Code:            code,
		TokenHash:       crypto.HashToken(token),
		RequireApproval: requireApproval,
		CreatedAt:       now,
		ExpiresAt:       expires,
	}
	err = s.persistLocked()
	return code, token, expires, err
}

// ConsumePairingTicket validates and marks a pairing code (or code+token) as used.
func (s *Store) ConsumePairingTicket(code, token string) (PairingTicket, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.data.PairingTickets[code]
	if !ok {
		return PairingTicket{}, false, nil
	}
	if t.Used || time.Now().UTC().After(t.ExpiresAt) {
		delete(s.data.PairingTickets, code)
		_ = s.persistLocked()
		return PairingTicket{}, false, nil
	}
	if token != "" && crypto.HashToken(token) != t.TokenHash {
		return PairingTicket{}, false, nil
	}
	t.Used = true
	s.data.PairingTickets[code] = t
	return t, true, s.persistLocked()
}

// RegisterNode creates a new node record and returns the record + raw node token.
func (s *Store) RegisterNode(req protocol.JoinRequest, approved bool) (*protocol.NodeRecord, string, error) {
	nodeID := "node-" + crypto.RandomHex(6)
	rawToken := "dvenode_" + crypto.RandomHex(24)
	name := req.NodeName
	if name == "" {
		name = req.Hostname
	}
	if name == "" {
		name = nodeID
	}

	tokenHash := crypto.HashToken(rawToken)
	now := time.Now().UTC()
	rec := &protocol.NodeRecord{
		ID:             nodeID,
		Name:           name,
		TokenHash:      tokenHash,
		Approved:       approved,
		Online:         false,
		Hostname:       req.Hostname,
		OS:             req.OS,
		Arch:           req.Arch,
		AndroidVersion: req.AndroidVersion,
		AndroidModel:   req.AndroidModel,
		BatteryPct:     -1,
		Instances:      []protocol.InstanceInfo{},
		JoinedAt:       now,
		LastSeen:       now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Nodes[nodeID] = rec
	s.data.NodeTokens[nodeID] = tokenHash
	if err := s.persistLocked(); err != nil {
		return nil, "", err
	}
	cp := cloneNode(rec)
	return cp, rawToken, nil
}

// AuthenticateNode verifies a node ID and raw node token.
func (s *Store) AuthenticateNode(nodeID, rawToken string) (*protocol.NodeRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.data.Nodes[nodeID]
	if !ok {
		return nil, false
	}
	expectedHash := s.data.NodeTokens[nodeID]
	if expectedHash == "" {
		expectedHash = rec.TokenHash
	}
	if expectedHash == "" || crypto.HashToken(rawToken) != expectedHash {
		return nil, false
	}
	return cloneNode(rec), true
}

// ApproveNode marks a pending node as approved.
func (s *Store) ApproveNode(nodeID string) (*protocol.NodeRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data.Nodes[nodeID]
	if !ok {
		return nil, os.ErrNotExist
	}
	rec.Approved = true
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneNode(rec), nil
}

// DeleteNode removes a node from the cluster.
func (s *Store) DeleteNode(nodeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Nodes[nodeID]; !ok {
		return os.ErrNotExist
	}
	delete(s.data.Nodes, nodeID)
	delete(s.data.NodeTokens, nodeID)
	return s.persistLocked()
}

// GetNode returns a snapshot copy of a node by ID or Name.
func (s *Store) GetNode(idOrName string) (*protocol.NodeRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec, ok := s.data.Nodes[idOrName]; ok {
		return cloneNode(rec), true
	}
	for _, rec := range s.data.Nodes {
		if rec.Name == idOrName {
			return cloneNode(rec), true
		}
	}
	return nil, false
}

// ListNodes returns all nodes sorted by Name then ID.
func (s *Store) ListNodes() []*protocol.NodeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*protocol.NodeRecord, 0, len(s.data.Nodes))
	for _, rec := range s.data.Nodes {
		out = append(out, cloneNode(rec))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// SetNodeOnline updates the online state of a node.
func (s *Store) SetNodeOnline(nodeID string, online bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.data.Nodes[nodeID]; ok {
		rec.Online = online
		if online {
			rec.LastSeen = time.Now().UTC()
		}
		_ = s.persistLocked()
	}
}

// UpdateNodeHeartbeat updates live host metrics and instances from a node heartbeat.
func (s *Store) UpdateNodeHeartbeat(nodeID string, hb protocol.HostMetrics) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data.Nodes[nodeID]
	if !ok {
		return
	}
	rec.Online = true
	rec.LastSeen = time.Now().UTC()
	if hb.Hostname != "" {
		rec.Hostname = hb.Hostname
	}
	if hb.OS != "" {
		rec.OS = hb.OS
	}
	if hb.Arch != "" {
		rec.Arch = hb.Arch
	}
	rec.AndroidVersion = hb.AndroidVersion
	rec.AndroidModel = hb.AndroidModel
	rec.PageSize = hb.PageSize
	if hb.LANIP != "" {
		rec.LANIP = hb.LANIP
	}
	rec.RAMTotalMB = hb.RAMTotalMB
	rec.RAMUsedMB = hb.RAMUsedMB
	rec.DiskTotalMB = hb.DiskTotalMB
	rec.DiskFreeMB = hb.DiskFreeMB
	rec.BatteryPct = hb.BatteryPct
	rec.Charging = hb.Charging
	rec.TempC = hb.TempC
	rec.Capabilities = append([]string(nil), hb.Capabilities...)
	rec.Adapters = append([]string(nil), hb.Adapters...)

	insts := make([]protocol.InstanceInfo, len(hb.Instances))
	for i, inst := range hb.Instances {
		inst.NodeID = nodeID
		insts[i] = inst
	}
	rec.Instances = insts
	_ = s.persistLocked()
}

// UpsertNodeInstance immediately updates a single instance on a node after an RPC.
func (s *Store) UpsertNodeInstance(nodeID string, inst protocol.InstanceInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data.Nodes[nodeID]
	if !ok {
		return
	}
	inst.NodeID = nodeID
	replaced := false
	for i := range rec.Instances {
		if rec.Instances[i].ID == inst.ID {
			rec.Instances[i] = inst
			replaced = true
			break
		}
	}
	if !replaced {
		rec.Instances = append(rec.Instances, inst)
	}
	_ = s.persistLocked()
}

// RemoveNodeInstance deletes an instance from the cached node state immediately.
func (s *Store) RemoveNodeInstance(nodeID, instanceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.data.Nodes[nodeID]
	if !ok {
		return
	}
	filtered := rec.Instances[:0]
	for _, inst := range rec.Instances {
		if inst.ID != instanceID {
			filtered = append(filtered, inst)
		}
	}
	rec.Instances = filtered
	_ = s.persistLocked()
}

// MarkStaleNodesOffline marks nodes offline if they haven't sent a heartbeat within timeout.
func (s *Store) MarkStaleNodesOffline(timeout time.Duration) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, rec := range s.data.Nodes {
		if rec.Online && now.Sub(rec.LastSeen) > timeout {
			rec.Online = false
			changed = true
		}
	}
	if changed {
		_ = s.persistLocked()
	}
}

// StartTask records a new running task.
func (s *Store) StartTask(nodeID, nodeName, instanceID, action, user string) protocol.TaskRecord {
	t := protocol.TaskRecord{
		ID:         "task-" + crypto.RandomHex(6),
		NodeID:     nodeID,
		NodeName:   nodeName,
		InstanceID: instanceID,
		Action:     action,
		User:       user,
		Status:     "running",
		StartedAt:  time.Now().UTC(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Tasks = append([]protocol.TaskRecord{t}, s.data.Tasks...)
	if len(s.data.Tasks) > maxStoredTasks {
		s.data.Tasks = s.data.Tasks[:maxStoredTasks]
	}
	_ = s.persistLocked()
	return t
}

// FinishTask updates an existing task with its final status and message.
func (s *Store) FinishTask(taskID, status, msg string) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Tasks {
		if s.data.Tasks[i].ID == taskID {
			s.data.Tasks[i].Status = status
			s.data.Tasks[i].Message = msg
			s.data.Tasks[i].FinishedAt = now
			s.data.Tasks[i].DurationMs = now.Sub(s.data.Tasks[i].StartedAt).Milliseconds()
			break
		}
	}
	_ = s.persistLocked()
}

// ListTasks returns recent cluster tasks (newest first).
func (s *Store) ListTasks(limit int) []protocol.TaskRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := len(s.data.Tasks)
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]protocol.TaskRecord, n)
	copy(out, s.data.Tasks[:n])
	return out
}

func cloneNode(n *protocol.NodeRecord) *protocol.NodeRecord {
	cp := *n
	cp.Capabilities = append([]string(nil), n.Capabilities...)
	cp.Adapters = append([]string(nil), n.Adapters...)
	cp.Instances = make([]protocol.InstanceInfo, len(n.Instances))
	copy(cp.Instances, n.Instances)
	return &cp
}

// APITokenInfo excludes the credential and its storage hash.
type APITokenInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) APITokenList() []APITokenInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]APITokenInfo, 0, len(s.data.APITokens))
	for _, tok := range s.data.APITokens {
		out = append(out, APITokenInfo{tok.ID, tok.Name, tok.CreatedAt})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) RevokeAPIToken(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for hash, tok := range s.data.APITokens {
		if id == "" || tok.ID != id {
			continue
		}
		delete(s.data.APITokens, hash)
		if err := s.persistLocked(); err != nil {
			s.data.APITokens[hash] = tok
			return false, err
		}
		return true, nil
	}
	return false, nil
}
