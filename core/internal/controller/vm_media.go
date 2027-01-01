package controller

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Check the address actually dialed, including after redirects or DNS changes.
func publicMediaDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port != "443" {
		return nil, fmt.Errorf("only HTTPS on port 443 is supported")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 12 * time.Second}
	for _, a := range ips {
		ip := a.IP
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		if c, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); err == nil {
			return c, nil
		}
	}
	return nil, fmt.Errorf("no reachable public HTTPS endpoint")
}
func (h *vmHost) download(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL, SHA256 string }
	if decodeJSON(r, &in) != nil {
		writeError(w, 400, "Invalid source")
		return
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || !isoName.MatchString(path.Base(u.Path)) {
		writeError(w, 400, "Use a public HTTPS ISO URL")
		return
	}
	if b, err := hex.DecodeString(in.SHA256); err != nil || len(b) != 32 {
		writeError(w, 400, "Expected SHA-256 required")
		return
	}
	transport := &http.Transport{DialContext: publicMediaDial, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 2 * time.Hour, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 5 || next.URL.Scheme != "https" || next.URL.User != nil {
			return fmt.Errorf("invalid redirect")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	if err != nil {
		writeError(w, 400, "Invalid URL")
		return
	}
	res, err := client.Do(req)
	if err != nil {
		writeError(w, 502, "HTTPS download failed")
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		writeError(w, 502, res.Status)
		return
	}
	r.Body = res.Body
	r.SetPathValue("iso", path.Base(u.Path))
	r.Header.Set("X-ISO-SHA256", strings.ToLower(in.SHA256))
	h.upload(w, r)
}

// Use the on-disc label, not a possibly renamed upload. This is a
// compatibility hint, never a substitute for checking the image digest.
func opticalProfile(filename string) (arch string, windows bool) {
	f, err := os.Open(filename)
	if err != nil {
		return "", false
	}
	defer f.Close()
	var pvd [72]byte
	if _, err = f.ReadAt(pvd[:], 32768); err != nil || pvd[0] != 1 || string(pvd[1:6]) != "CD001" {
		return "", false
	}
	label := strings.ToLower(string(pvd[40:]))
	// Microsoft consumer media use a build-flavor field in the volume ID.
	switch {
	case strings.Contains(label, "_a64fre_"):
		return "aarch64", true
	case strings.Contains(label, "_x64fre_"):
		return "x86_64", true
	case strings.Contains(label, "_x86fre_"):
		return "i386", true
	}
	fields := strings.Fields(label)
	if len(fields) < 3 || fields[0] != "debian" && !strings.HasPrefix(fields[0], "alpine-") {
		return "", false
	}
	switch fields[2] {
	case "arm64", "aarch64":
		return "aarch64", false
	case "amd64", "x86_64":
		return "x86_64", false
	case "x86", "i386":
		return "i386", false
	}
	return "", false
}
func opticalArch(filename string) string {
	arch, _ := opticalProfile(filename)
	return arch
}
func (h *vmHost) compatibleISO(m machine) bool {
	arch, windows := opticalProfile(filepath.Join(h.root, "media", m.ISO))
	return arch == "" || (windows == (m.Windows != "") && (arch == m.Arch || arch == "i386" && m.Arch == "x86_64"))
}

func (h *vmHost) removeMedia(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("iso")
	if !isoName.MatchString(name) {
		writeError(w, 400, "Invalid ISO name")
		return
	}
	h.mediaMu.Lock()
	defer h.mediaMu.Unlock()
	h.Lock()
	defer h.Unlock()
	entries, err := os.ReadDir(h.root)
	if err != nil {
		writeError(w, 500, "Cannot check media references")
		return
	}
	for _, e := range entries {
		if !vmName.MatchString(e.Name()) {
			continue
		}
		m, err := h.read(e.Name())
		dir := filepath.Join(h.root, e.Name())
		if h.procs[e.Name()] == nil {
			marker, readErr := os.ReadFile(filepath.Join(dir, "running"))
			if string(marker) == name || readErr != nil && !os.IsNotExist(readErr) {
				lock, lockErr := lockMachine(dir)
				if lockErr != nil {
					writeError(w, 409, "Another process may be using this ISO")
					return
				}
				lock.Close()
			}
		}
		if err != nil || m.ISO == name || h.attached[e.Name()] == name {
			writeError(w, 409, "Check the VM inventory and eject this ISO from all guests first")
			return
		}
	}
	if err := os.Remove(filepath.Join(h.root, "media", name)); err != nil {
		if os.IsNotExist(err) {
			writeError(w, 404, "Unknown ISO")
		} else {
			writeError(w, 500, "Could not remove ISO")
		}
		return
	}
	writeJSON(w, 200, true)
}
