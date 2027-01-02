package guestmod

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Optional AGPL modules stay in separate processes. DroidVE only probes a socket.
type Info struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	License   string `json:"license"`
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
	MediaKind string `json:"mediaKind,omitempty"`
}

var catalog = []Info{
	{ID: "droidmony", Title: "Droidmony", License: "AGPL-3.0", MediaKind: "droidmony", Detail: "Separate AGPL-3.0 module. Import HarmonyOS firmware first. The module is not linked into DroidVE."},
	{ID: "appine", Title: "Appine", License: "AGPL-3.0-or-later", Detail: "Separate AGPL-3.0-or-later module. The userspace kernel is not linked into DroidVE."},
}

func socketPath(dataDir, id string) string {
	if env := strings.TrimSpace(os.Getenv("DROIDVE_MODULE_" + strings.ToUpper(id) + "_SOCKET")); env != "" {
		return env
	}
	return filepath.Join(dataDir, "modules", id+".sock")
}

func List(dataDir string, mediaKinds map[string]bool) []Info {
	out := make([]Info, 0, len(catalog))
	for _, item := range catalog {
		info := item
		if item.MediaKind != "" && !mediaKinds[item.MediaKind] {
			info.Detail = "Import user-supplied " + item.MediaKind + " firmware before starting this module."
			out = append(out, info)
			continue
		}
		if err := probe(socketPath(dataDir, item.ID)); err != nil {
			info.Detail = item.Detail + " Socket is not answering."
			out = append(out, info)
			continue
		}
		info.Available = true
		info.Detail = "Separate " + item.License + " process answered on its module socket."
		out = append(out, info)
	}
	return out
}

func Start(dataDir, id string, mediaKinds map[string]bool) (Info, error) {
	for _, info := range List(dataDir, mediaKinds) {
		if info.ID != id {
			continue
		}
		if !info.Available {
			return info, fmt.Errorf("%s", info.Detail)
		}
		if err := call(socketPath(dataDir, id), "start"); err != nil {
			return info, err
		}
		return info, nil
	}
	return Info{}, fmt.Errorf("unknown module")
}

func probe(socket string) error {
	return call(socket, "info")
}

func call(socket, method string) error {
	conn, err := net.DialTimeout("unix", socket, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := json.NewEncoder(conn).Encode(map[string]string{"protocol": "droidve-guest-module/v1", "method": method}); err != nil {
		return err
	}
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return fmt.Errorf("%s", resp.Error)
	}
	return nil
}
