package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
)

const (
	DefaultPort    = 48443
	DiscoverMagic  = "DROIDVE_DISCOVER"
	ProtocolMarker = "droidve-discover/v1"
)

// Responder listens on UDP port 48443 (by default) and replies to DROIDVE_DISCOVER packets
// with the controller URL and CA fingerprint so Android devices can auto-discover the controller on LAN.
type Responder struct {
	Port         int
	Announcement protocol.DiscoveryAnnouncement
	conn         *net.UDPConn
}

// Start launches the UDP responder in a background goroutine until ctx is canceled.
func (r *Responder) Start(ctx context.Context) error {
	if r.Port <= 0 {
		return nil
	}
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: r.Port}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return fmt.Errorf("listen udp discovery :%d: %w", r.Port, err)
	}
	r.conn = conn

	if r.Announcement.Protocol == "" {
		r.Announcement.Protocol = ProtocolMarker
	}
	payload, err := json.Marshal(r.Announcement)
	if err != nil {
		conn.Close()
		return err
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	go func() {
		buf := make([]byte, 1024)
		for {
			n, remote, err := conn.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			msg := strings.TrimSpace(string(buf[:n]))
			if strings.HasPrefix(msg, DiscoverMagic) {
				if _, err := conn.WriteToUDP(payload, remote); err != nil {
					log.Printf("[discovery] reply to %s failed: %v", remote.String(), err)
				}
			}
		}
	}()

	return nil
}

// LocalPort returns the actual bound UDP port (useful when Port is ephemeral or tested).
func (r *Responder) LocalPort() int {
	if r.conn == nil {
		return r.Port
	}
	if addr, ok := r.conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.Port
	}
	return r.Port
}

// Discover broadcasts DROIDVE_DISCOVER on LAN (or sends to targetAddr if provided) and collects controller announcements.
func Discover(ctx context.Context, port int, timeout time.Duration, targetIP string) ([]protocol.DiscoveryAnnouncement, error) {
	if port <= 0 {
		port = DefaultPort
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	ip := net.IPv4bcast
	if targetIP != "" {
		if parsed := net.ParseIP(targetIP); parsed != nil {
			ip = parsed
		}
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	dst := &net.UDPAddr{IP: ip, Port: port}
	if _, err := conn.WriteToUDP([]byte(DiscoverMagic), dst); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetReadDeadline(deadline)

	seen := make(map[string]bool)
	var results []protocol.DiscoveryAnnouncement
	buf := make([]byte, 2048)

	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		var ann protocol.DiscoveryAnnouncement
		if err := json.Unmarshal(buf[:n], &ann); err != nil {
			continue
		}
		if ann.ControllerURL != "" && !seen[ann.ControllerURL] {
			seen[ann.ControllerURL] = true
			results = append(results, ann)
		}
	}
	return results, nil
}
