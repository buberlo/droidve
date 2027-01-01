package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/store"
	"github.com/gorilla/websocket"
)

var (
	ErrNodeOffline = errors.New("node is offline")
	ErrRPCTimeout  = errors.New("agent rpc timeout")
)

type consoleFrame struct {
	Data   []byte
	Closed bool
	Reason string
}

// AgentConn represents an active outbound WebSocket connection from a node agent.
type AgentConn struct {
	NodeID string
	conn   *websocket.Conn

	giteaOwner atomic.Bool
	writeMu    sync.Mutex

	pendingMu sync.Mutex
	pending   map[string]chan protocol.RPCMessage

	done chan struct{}
	once sync.Once
}

func newAgentConn(nodeID string, conn *websocket.Conn) *AgentConn {
	return &AgentConn{
		NodeID:  nodeID,
		conn:    conn,
		pending: make(map[string]chan protocol.RPCMessage),
		done:    make(chan struct{}),
	}
}

func (a *AgentConn) Send(msg protocol.RPCMessage) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	_ = a.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return a.conn.WriteJSON(msg)
}

func (a *AgentConn) Close() {
	a.once.Do(func() {
		close(a.done)
		_ = a.conn.Close()
		a.pendingMu.Lock()
		for id, ch := range a.pending {
			close(ch)
			delete(a.pending, id)
		}
		a.pendingMu.Unlock()
	})
}

// Hub manages all active agent WebSocket connections, RPC multiplexing, and console routing.
type Hub struct {
	store *store.Store

	mu     sync.RWMutex
	agents map[string]*AgentConn
	wg     sync.WaitGroup

	consoleMu sync.RWMutex
	consoles  map[string]chan consoleFrame

	onHeartbeat  func(nodeID string, hb protocol.HostMetrics)
	onDisconnect func(nodeID string)
}

func NewHub(st *store.Store) *Hub {
	return &Hub{
		store:    st,
		agents:   make(map[string]*AgentConn),
		consoles: make(map[string]chan consoleFrame),
	}
}

// SetCallbacks installs optional hooks for agent heartbeats and disconnects.
func (h *Hub) SetCallbacks(onHeartbeat func(string, protocol.HostMetrics), onDisconnect func(string)) {
	h.onHeartbeat = onHeartbeat
	h.onDisconnect = onDisconnect
}

// Register attaches a new agent WebSocket connection and runs its read loop until disconnect.
func (h *Hub) ServeAgent(nodeID string, ws *websocket.Conn) {
	h.wg.Add(1)
	defer h.wg.Done()

	ac := newAgentConn(nodeID, ws)

	h.mu.Lock()
	if prev, ok := h.agents[nodeID]; ok {
		prev.Close()
	}
	h.agents[nodeID] = ac
	h.mu.Unlock()

	h.store.SetNodeOnline(nodeID, true)
	log.Printf("[hub] agent connected: %s", nodeID)

	defer func() {
		ac.Close()
		disconnected := false
		h.mu.Lock()
		if cur, ok := h.agents[nodeID]; ok && cur == ac {
			delete(h.agents, nodeID)
			h.store.SetNodeOnline(nodeID, false)
			disconnected = true
		}
		h.mu.Unlock()
		if disconnected && h.onDisconnect != nil {
			h.onDisconnect(nodeID)
		}
		log.Printf("[hub] agent disconnected: %s", nodeID)
	}()

	ws.SetReadLimit(64 * 1024 * 1024) // 64 MiB for HTTP proxy payloads
	_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
	ws.SetPongHandler(func(string) error {
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	// Periodic ping keepalive
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ac.done:
				return
			case <-ticker.C:
				ac.writeMu.Lock()
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				err := ws.WriteMessage(websocket.PingMessage, nil)
				ac.writeMu.Unlock()
				if err != nil {
					ac.Close()
					return
				}
			}
		}
	}()

	for {
		var msg protocol.RPCMessage
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(90 * time.Second))

		switch msg.Type {
		case "res":
			ac.pendingMu.Lock()
			ch, ok := ac.pending[msg.ID]
			if ok {
				delete(ac.pending, msg.ID)
			}
			ac.pendingMu.Unlock()
			if ok {
				select {
				case ch <- msg:
				default:
				}
			}

		case "event":
			h.handleAgentEvent(ac, msg)
		}
	}
}

func (h *Hub) handleAgentEvent(ac *AgentConn, msg protocol.RPCMessage) {
	nodeID := ac.NodeID
	switch msg.Method {
	case "heartbeat":
		var hb protocol.HostMetrics
		if err := json.Unmarshal(msg.Params, &hb); err != nil {
			log.Printf("[hub] invalid heartbeat from %s: %v", nodeID, err)
			return
		}
		ac.giteaOwner.Store(slices.Contains(hb.Capabilities, protocol.CapGiteaOwner))
		h.store.UpdateNodeHeartbeat(nodeID, hb)
		if h.onHeartbeat != nil {
			h.onHeartbeat(nodeID, hb)
		}

	case "console_output":
		var ev protocol.ConsoleOutputEvent
		if err := json.Unmarshal(msg.Params, &ev); err != nil {
			return
		}
		h.consoleMu.RLock()
		ch, ok := h.consoles[ev.SessionID]
		h.consoleMu.RUnlock()
		if ok {
			select {
			case ch <- consoleFrame{Data: ev.Data}:
			default:
			}
		}

	case "console_exit":
		var ev protocol.ConsoleExitEvent
		if err := json.Unmarshal(msg.Params, &ev); err != nil {
			return
		}
		h.consoleMu.RLock()
		ch, ok := h.consoles[ev.SessionID]
		h.consoleMu.RUnlock()
		if ok {
			select {
			case ch <- consoleFrame{Closed: true, Reason: ev.Reason}:
			default:
			}
		}
	}
}

// IsOnline reports whether an agent currently has an active WebSocket connection.
func (h *Hub) IsOnline(nodeID string) bool {
	h.mu.RLock()
	_, ok := h.agents[nodeID]
	h.mu.RUnlock()
	return ok
}

// Disconnect closes any active connection for a node (e.g. upon node deletion).
func (h *Hub) Disconnect(nodeID string) {
	h.mu.Lock()
	ac, ok := h.agents[nodeID]
	if ok {
		delete(h.agents, nodeID)
	}
	h.mu.Unlock()
	if ok {
		ac.Close()
	}
}

// Shutdown closes all active agent WebSocket connections and waits for handlers to finish.
func (h *Hub) Shutdown() {
	h.mu.Lock()
	conns := make([]*AgentConn, 0, len(h.agents))
	for id, ac := range h.agents {
		conns = append(conns, ac)
		delete(h.agents, id)
	}
	h.mu.Unlock()
	for _, ac := range conns {
		ac.Close()
	}
	h.wg.Wait()
}

// Call invokes a JSON-RPC method on a connected agent and waits for the response.
func (h *Hub) Call(ctx context.Context, nodeID, method string, params any, resultOut any) error {
	h.mu.RLock()
	ac, ok := h.agents[nodeID]
	h.mu.RUnlock()
	if !ok {
		return ErrNodeOffline
	}

	// Never send the owner password to a legacy worker. A cached capability
	// on the node record can outlive its WebSocket after a downgrade.
	if method == "create_instance" {
		spec, valid := params.(protocol.InstanceSpec)
		if !valid {
			return fmt.Errorf("invalid create request")
		}
		if spec.Appliance == "gitea" && !ac.giteaOwner.Load() {
			return fmt.Errorf("Update this worker for Gitea administrator setup and wait for its next heartbeat")
		}
	}
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("marshal rpc params: %w", err)
		}
		rawParams = b
	}

	reqID := crypto.RandomHex(8)
	respCh := make(chan protocol.RPCMessage, 1)

	ac.pendingMu.Lock()
	select {
	case <-ac.done:
		ac.pendingMu.Unlock()
		return ErrNodeOffline
	default:
		ac.pending[reqID] = respCh
	}
	ac.pendingMu.Unlock()

	defer func() {
		ac.pendingMu.Lock()
		delete(ac.pending, reqID)
		ac.pendingMu.Unlock()
	}()

	req := protocol.RPCMessage{
		Type:   "req",
		ID:     reqID,
		Method: method,
		Params: rawParams,
	}
	if err := ac.Send(req); err != nil {
		return fmt.Errorf("send rpc %s: %w", method, err)
	}

	select {
	case res, open := <-respCh:
		if !open {
			return ErrNodeOffline
		}
		if res.Error != "" {
			return errors.New(res.Error)
		}
		if resultOut != nil && len(res.Result) > 0 {
			if err := json.Unmarshal(res.Result, resultOut); err != nil {
				return fmt.Errorf("decode rpc %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrRPCTimeout
		}
		return ctx.Err()
	case <-ac.done:
		return ErrNodeOffline
	}
}

// SendEvent sends a one-way event message to a connected agent.
func (h *Hub) SendEvent(nodeID, method string, params any) error {
	h.mu.RLock()
	ac, ok := h.agents[nodeID]
	h.mu.RUnlock()
	if !ok {
		return ErrNodeOffline
	}

	// Never send the owner password to a legacy worker. A cached capability
	// on the node record can outlive its WebSocket after a downgrade.
	if method == "create_instance" {
		spec, valid := params.(protocol.InstanceSpec)
		if !valid {
			return fmt.Errorf("invalid create request")
		}
		if spec.Appliance == "gitea" && !ac.giteaOwner.Load() {
			return fmt.Errorf("Update this worker for Gitea administrator setup and wait for its next heartbeat")
		}
	}
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}
	return ac.Send(protocol.RPCMessage{
		Type:   "event",
		Method: method,
		Params: rawParams,
	})
}

// RegisterConsole subscribes to console output frames for a session ID.
func (h *Hub) RegisterConsole(sessionID string) chan consoleFrame {
	ch := make(chan consoleFrame, 128)
	h.consoleMu.Lock()
	h.consoles[sessionID] = ch
	h.consoleMu.Unlock()
	return ch
}

// UnregisterConsole removes a console subscriber.
func (h *Hub) UnregisterConsole(sessionID string) {
	h.consoleMu.Lock()
	delete(h.consoles, sessionID)
	h.consoleMu.Unlock()
}
