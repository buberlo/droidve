package controller

import (
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/buberlo/droidve/internal/gateway"
	"github.com/buberlo/droidve/internal/relay"
)

type accessSession struct {
	mu        sync.Mutex
	active    *gateway.Gateway
	link      *relay.Session
	endpoint  string
	timer     *time.Timer
	Expires   time.Time
	Subnet    string
	PublicKey string
	Port      uint16
}

func (a *accessSession) close() {
	if a.active != nil {
		a.timer.Stop()
		a.active.Revoke()
		a.link.Close()
		a.link = nil
		a.endpoint = ""
		a.active = nil
		a.PublicKey = ""
		a.Subnet = ""
		a.Port = 0
		a.Expires = time.Time{}
	}
}
func grantLifetime(minutes *int) (time.Duration, bool) {
	if minutes == nil {
		return time.Hour, true
	}
	if *minutes < 1 || *minutes > 60 {
		return 0, false
	}
	return time.Duration(*minutes) * time.Minute, true
}

func (s *Server) wireguard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil || (r.Method != "GET" && r.Header.Get("Origin") != "https://"+r.Host) {
		writeError(w, 403, "Use the HTTPS dashboard")
		return
	}
	a := &s.access
	a.mu.Lock()
	defer a.mu.Unlock()
	_, port, _ := net.SplitHostPort(s.cfg.ListenAddr)
	dst, _ := strconv.ParseUint(port, 10, 16)
	if a.active != nil && a.active.Remaining() == 0 {
		a.close()
	}
	switch r.Method {
	case "POST":
		if a.active != nil {
			writeError(w, 409, "Revoke the current peer first")
			return
		}
		var input struct {
			Peer, Subnet, Relay, RelayToken, RelayCA, RelayEndpoint string
			Port                                                    uint16
			DurationMinutes                                         *int
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 12288)).Decode(&input) != nil {
			writeError(w, 400, "Invalid access request")
			return
		}
		duration, valid := grantLifetime(input.DurationMinutes)
		if !valid {
			writeError(w, 400, "Choose an access duration from 1 to 60 minutes")
			return
		}
		var lan netip.Prefix
		if input.Subnet != "" {
			prefix, e := netip.ParsePrefix(input.Subnet)
			if e != nil || prefix != prefix.Masked() {
				writeError(w, 400, "Enter a private network in CIDR notation")
				return
			}
			lan = prefix
		}
		active, e := gateway.Start(input.Peer, input.Port, uint16(dst), lan, duration)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		if input.Relay != "" {
			if !relay.ValidEndpoint(input.RelayEndpoint) {
				active.Revoke()
				writeError(w, 400, "Enter the relay UDP endpoint")
				return
			}
			link, err := relay.Start(r.Context(), input.Relay, input.RelayToken, input.RelayCA, input.Port)
			if err != nil {
				active.Revoke()
				writeError(w, 400, err.Error())
				return
			}
			a.link = link
			a.endpoint = input.RelayEndpoint
		}
		a.active = active
		a.PublicKey = active.PublicKey
		a.Subnet = input.Subnet
		a.Port = input.Port
		a.Expires = time.Now().Add(active.Remaining())
		a.timer = time.AfterFunc(min(time.Second, active.Remaining()), func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.active == active {
				if left := active.Remaining(); left > 0 {
					a.timer.Reset(min(time.Second, left))
					return
				}
				a.close()
			}
		})
	case "DELETE":
		if expected := r.Header.Get("If-Match"); expected != "" && (a.active == nil || expected != strconv.Quote(a.PublicKey)) {
			writeError(w, http.StatusPreconditionFailed, "Access changed. Review the current peer before revoking.")
			return
		}
		a.close()
	case "GET":
	default:
		writeError(w, 405, "Method not allowed")
		return
	}
	var remaining int64
	if a.active != nil {
		remaining = max(0, int64((a.active.Remaining()+time.Second-1)/time.Second))
	}
	writeJSON(w, 200, map[string]any{"remainingSeconds": remaining, "active": a.active != nil, "relayConnected": a.link.Active(), "relayEndpoint": a.endpoint, "expires": a.Expires, "publicKey": a.PublicKey, "port": a.Port, "subnet": a.Subnet, "address": gateway.Client, "dashboard": gateway.Dashboard, "dashboardPort": dst})
}
