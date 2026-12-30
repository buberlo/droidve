package protocol

import (
	"encoding/json"
	"time"
)

// InstanceState represents the lifecycle state of a guest instance.
type InstanceState string

const (
	StateCreating InstanceState = "CREATING"
	StateStopped  InstanceState = "STOPPED"
	StateStarting InstanceState = "STARTING"
	StateRunning  InstanceState = "RUNNING"
	StateStopping InstanceState = "STOPPING"
	StateFailed   InstanceState = "FAILED"
)

// Capability constants advertised by runtime adapters and nodes.
const (
	CapHeadless         = "HEADLESS"
	CapMultiInstance    = "MULTI_INSTANCE"
	CapTextConsole      = "TEXT_CONSOLE"
	CapGraphicalConsole = "GRAPHICAL_CONSOLE"
	CapGPUVulkan        = "GPU_VULKAN"
	CapSnapshotFS       = "SNAPSHOT_FS"
	CapGuestExec        = "GUEST_EXEC"
	CapPortMapping      = "PORT_MAPPING"
)

// PortMapping maps a guest loopback port to an optional LAN port.
type PortMapping struct {
	Name  string `json:"name" yaml:"name"`
	Guest int    `json:"guest" yaml:"guest"`
	LAN   int    `json:"lan,omitempty" yaml:"lan,omitempty"`
}

// VolumeSpec describes a persistent volume path inside a guest.
type VolumeSpec struct {
	Name string `json:"name" yaml:"name"`
	Path string `json:"path" yaml:"path"`
}

// InstanceSpec defines how to create and run a guest instance.
type InstanceSpec struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Appliance       string            `json:"appliance,omitempty"`
	Adapter         string            `json:"adapter"` // e.g. "linux-pocketlinux" or "host-exec"
	Arch            string            `json:"arch,omitempty"`
	Fakeroot        *bool             `json:"fakeroot,omitempty"`
	RootfsSource    string            `json:"rootfs_source,omitempty"` // controller://, http(s)://, local dir, or tar.gz/tar.zst path
	RootfsSHA256    string            `json:"rootfs_sha256,omitempty"`
	Command         []string          `json:"command"`
	Env             map[string]string `json:"env,omitempty"`
	WorkDir         string            `json:"workdir,omitempty"`
	Ports           []PortMapping     `json:"ports,omitempty"`
	Volumes         []VolumeSpec      `json:"volumes,omitempty"`
	MemoryTargetMiB int               `json:"memory_target_mib,omitempty"`
	AutoStart       bool              `json:"auto_start,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
}

// InstanceInfo is the runtime view of an instance reported by an agent.
type InstanceInfo struct {
	ID              string            `json:"id"`
	NodeID          string            `json:"node_id,omitempty"`
	Name            string            `json:"name"`
	Appliance       string            `json:"appliance,omitempty"`
	Adapter         string            `json:"adapter"`
	Fakeroot        *bool             `json:"fakeroot,omitempty"`
	Status          InstanceState     `json:"status"`
	PID             int               `json:"pid,omitempty"`
	ExitCode        int               `json:"exit_code,omitempty"`
	LastError       string            `json:"last_error,omitempty"`
	RootfsPath      string            `json:"rootfs_path,omitempty"`
	Command         []string          `json:"command,omitempty"`
	Env             map[string]string `json:"env,omitempty"`
	Ports           []PortMapping     `json:"ports,omitempty"`
	ServiceURLs     map[string]string `json:"service_urls,omitempty"`
	RAMMiB          int               `json:"ram_mb"`
	MemoryTargetMiB int               `json:"memory_target_mib,omitempty"`
	StartedAt       *time.Time        `json:"started_at,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
}

// ImageInfo describes an appliance rootfs archive served by the controller.
type ImageInfo struct {
	Filename  string    `json:"filename"`
	SizeBytes int64     `json:"size_bytes"`
	SHA256    string    `json:"sha256"`
	ModTime   time.Time `json:"mod_time"`
	URL       string    `json:"url"`
}

// SnapshotInfo describes a saved instance snapshot.
type SnapshotInfo struct {
	ID          string    `json:"id"`
	InstanceID  string    `json:"instance_id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	SHA256      string    `json:"sha256"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// HostMetrics represents telemetry reported periodically by an agent.
type HostMetrics struct {
	Hostname       string         `json:"hostname"`
	OS             string         `json:"os"`
	Arch           string         `json:"arch"`
	AndroidVersion string         `json:"android_version,omitempty"`
	PageSize       int            `json:"page_size,omitempty"`
	LANIP          string         `json:"lan_ip,omitempty"`
	RAMTotalMB     int            `json:"ram_total_mb"`
	RAMUsedMB      int            `json:"ram_used_mb"`
	DiskTotalMB    int            `json:"disk_total_mb,omitempty"`
	DiskFreeMB     int            `json:"disk_free_mb"`
	BatteryPct     int            `json:"battery_pct"` // -1 if unknown / no battery
	Charging       bool           `json:"charging"`
	TempC          float64        `json:"temp_c"` // <= 0 if unknown
	Capabilities   []string       `json:"capabilities"`
	Adapters       []string       `json:"adapters,omitempty"`
	Instances      []InstanceInfo `json:"instances"`
	Timestamp      time.Time      `json:"timestamp"`
}

// NodeRecord stores persistent node registration and live telemetry on the controller.
type NodeRecord struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	TokenHash      string         `json:"-"`
	Approved       bool           `json:"approved"`
	Online         bool           `json:"online"`
	Hostname       string         `json:"hostname,omitempty"`
	OS             string         `json:"os,omitempty"`
	Arch           string         `json:"arch,omitempty"`
	AndroidVersion string         `json:"android_version,omitempty"`
	PageSize       int            `json:"page_size,omitempty"`
	LANIP          string         `json:"lan_ip,omitempty"`
	RAMTotalMB     int            `json:"ram_total_mb"`
	RAMUsedMB      int            `json:"ram_used_mb"`
	DiskTotalMB    int            `json:"disk_total_mb"`
	DiskFreeMB     int            `json:"disk_free_mb"`
	BatteryPct     int            `json:"battery_pct"`
	Charging       bool           `json:"charging"`
	TempC          float64        `json:"temp_c"`
	Capabilities   []string       `json:"capabilities,omitempty"`
	Adapters       []string       `json:"adapters,omitempty"`
	Instances      []InstanceInfo `json:"instances"`
	JoinedAt       time.Time      `json:"joined_at"`
	LastSeen       time.Time      `json:"last_seen"`
}

// TaskRecord represents a cluster operation for the Proxmox-style tasks drawer.
type TaskRecord struct {
	ID         string    `json:"id"`
	NodeID     string    `json:"node_id,omitempty"`
	NodeName   string    `json:"node_name,omitempty"`
	InstanceID string    `json:"instance_id,omitempty"`
	Action     string    `json:"action"`
	User       string    `json:"user"`
	Status     string    `json:"status"` // running, ok, error
	Message    string    `json:"message,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	DurationMs int64     `json:"duration_ms"`
}

// PairingResponse is returned by POST /api/v1/cluster/pairing.
type PairingResponse struct {
	Code            string    `json:"code"`
	Token           string    `json:"token"`
	ControllerURL   string    `json:"controller_url"`
	Fingerprint     string    `json:"fingerprint"`
	JoinURI         string    `json:"join_uri"`
	QRSVG           string    `json:"qr_svg"`
	RequireApproval bool      `json:"require_approval"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// JoinRequest is sent by a node agent to POST /api/v1/cluster/join.
type JoinRequest struct {
	PairingCode    string `json:"pairing_code"`
	Token          string `json:"token,omitempty"`
	NodeName       string `json:"node_name"`
	Hostname       string `json:"hostname,omitempty"`
	OS             string `json:"os,omitempty"`
	Arch           string `json:"arch,omitempty"`
	AndroidVersion string `json:"android_version,omitempty"`
}

// JoinResponse is returned to a node agent on successful registration.
type JoinResponse struct {
	NodeID    string `json:"node_id"`
	NodeName  string `json:"node_name"`
	NodeToken string `json:"node_token"`
	Approved  bool   `json:"approved"`
	Status    string `json:"status"` // "approved" or "pending"
}

// RPCMessage is the envelope exchanged over /api/v1/agent/ws.
// Type:
//   - "req": RPC request expecting a "res" with matching ID
//   - "res": RPC response with matching ID
//   - "event": one-way notification (e.g. heartbeat, console_output, console_exit)
type RPCMessage struct {
	Type   string          `json:"type"`
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// ConsoleOpenParams opens a PTY console stream for an instance.
type ConsoleOpenParams struct {
	SessionID  string `json:"session_id"`
	InstanceID string `json:"instance_id"`
	Cols       uint16 `json:"cols,omitempty"`
	Rows       uint16 `json:"rows,omitempty"`
}

// ConsoleInputParams sends raw input bytes (base64 or UTF-8) to a PTY console.
type ConsoleInputParams struct {
	SessionID string `json:"session_id"`
	Data      []byte `json:"data"`
}

// ConsoleResizeParams resizes a PTY console.
type ConsoleResizeParams struct {
	SessionID string `json:"session_id"`
	Cols      uint16 `json:"cols"`
	Rows      uint16 `json:"rows"`
}

// ConsoleCloseParams closes a console subscriber.
type ConsoleCloseParams struct {
	SessionID string `json:"session_id"`
}

// ConsoleOutputEvent streams PTY output back from agent to controller.
type ConsoleOutputEvent struct {
	SessionID  string `json:"session_id"`
	InstanceID string `json:"instance_id"`
	Data       []byte `json:"data"`
}

// ConsoleExitEvent notifies controller when a console stream closes.
type ConsoleExitEvent struct {
	SessionID  string `json:"session_id"`
	InstanceID string `json:"instance_id"`
	Reason     string `json:"reason,omitempty"`
}

// HTTPProxyRequest tunnels an HTTP request from controller to an agent's guest port.
type HTTPProxyRequest struct {
	InstanceID string              `json:"instance_id"`
	Port       int                 `json:"port"`
	Method     string              `json:"method"`
	Path       string              `json:"path"`
	RawQuery   string              `json:"raw_query,omitempty"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       []byte              `json:"body,omitempty"`
}

// HTTPProxyResponse returns the tunneled HTTP response from agent to controller.
type HTTPProxyResponse struct {
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       []byte              `json:"body,omitempty"`
}

// CloneParams describes cloning an existing instance.
type CloneParams struct {
	InstanceID string `json:"instance_id"`
	NewName    string `json:"new_name"`
}

// SnapshotParams describes creating a snapshot.
type SnapshotParams struct {
	InstanceID  string `json:"instance_id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// RestoreSnapshotParams describes restoring a snapshot.
type RestoreSnapshotParams struct {
	InstanceID string `json:"instance_id"`
	SnapshotID string `json:"snapshot_id"`
}

// GetLogsParams requests recent console logs.
type GetLogsParams struct {
	InstanceID string `json:"instance_id"`
	TailLines  int    `json:"tail_lines,omitempty"`
}

// GetLogsResult returns log lines.
type GetLogsResult struct {
	InstanceID string `json:"instance_id"`
	Logs       string `json:"logs"`
}

// DiscoveryAnnouncement is sent by the controller over UDP port 48443.
type DiscoveryAnnouncement struct {
	Protocol      string `json:"protocol"`
	ClusterName   string `json:"cluster_name"`
	ControllerURL string `json:"controller_url"`
	Fingerprint   string `json:"fingerprint"`
	Version       string `json:"version"`
}
