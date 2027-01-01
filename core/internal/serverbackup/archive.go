// Package serverbackup handles cold recovery of a combined Android host.
// The app must be stopped before export. Import never overwrites a host.
package serverbackup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/guestarchive"
	"github.com/buberlo/droidve/internal/protocol"
	"github.com/buberlo/droidve/internal/store"
	"github.com/buberlo/droidve/internal/vault"
)

var ErrRestoreBudget = errors.New("insufficient restore budget")
var ErrIncompatibleSettings = errors.New("unsupported or invalid server settings")

type Settings struct {
	SMB                    []SMBFolder
	NFS                    []NFSFolder
	ISCSI                  []BlockSource
	MountOnly              []FolderRule
	SparseDisks            bool
	Folders                []FolderRule
	Mounts                 map[string]string
	Password, Recipient    string
	Kit                    bool
	SourceConfirmed        bool
	ResetSessionsAndTokens bool
}
type Inventory struct {
	PortIssues map[string][]string `json:",omitempty"`
	Guests     map[string]GuestRecord
	MountOnly  []FolderRule `json:",omitempty"`
	Folders    []FolderRule
	Format     string
	Version    string
	Created    time.Time
	Planned    bool
	Files      int
	Bytes      int64
}

func included(name string) bool {
	if name == "files" || name == "shared_prefs" || name == "shared_prefs/droidve_prefs.xml" {
		return true
	}
	if !strings.HasPrefix(name, "files/") {
		return false
	}
	for _, prefix := range []string{"files/cache", "files/tmp", "files/controller/tmp", "files/agent/tmp", "files/agent/cache", "files/agent.log"} {
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			return false
		}
	}
	return true
}

func applePath(name string) string {
	relative, ok := strings.CutPrefix(name, "files/apple/")
	if !ok {
		return ""
	}
	first, rest, _ := strings.Cut(relative, "/")
	switch first {
	case "pad", "tv", "mac", "watch":
		return rest
	}
	return relative
}

func transientApplePipe(name string) bool {
	relative := applePath(name)
	if relative == "quick-actions.fifo" || relative == "root/private/var/mobile/Media/iDroidInbox/.wake" {
		return true
	}
	const apps = "root/private/var/mobile/Containers/Data/Application/"
	if !strings.HasPrefix(relative, apps) {
		return false
	}
	id, tail, _ := strings.Cut(strings.TrimPrefix(relative, apps), "/")
	return id != "" && (tail == "Library/Caches/idroid-clip-in" || tail == "Library/Caches/idroid-clip-out")
}

// Only guest filesystems contain persistent links. VM loader links are rebuilt on launch.
func guestLink(name string) bool {
	if strings.HasPrefix(applePath(name), "root/") {
		return true
	}
	parts := strings.SplitN(name, "/", 6)
	return len(parts) == 6 && parts[0] == "files" && parts[1] == "agent" && parts[2] == "instances" && parts[4] == "rootfs"
}
func Export(home, output, version string, c Settings) error {
	home, e := filepath.Abs(home)
	if e != nil {
		return e
	}
	output, e = filepath.Abs(output)
	if e != nil {
		return e
	}
	if strings.HasPrefix(output, home+"/") && !strings.HasPrefix(output, filepath.Join(home, "cache")+"/") {
		return fmt.Errorf("choose a destination outside the source tree")
	}
	if _, e = os.Stat(filepath.Join(home, "files/controller/state.json")); e != nil {
		return e
	}
	f, e := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	committed := false
	defer func() {
		f.Close()
		if !committed {
			os.Remove(output)
		}
	}()
	if e = ExportTo(home, f, version, c); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	committed = true
	return nil
}

// ExportTo streams directly into a document provider. Discard partial output on error.
func ExportTo(home string, dst io.Writer, version string, c Settings) error {
	home, e := filepath.Abs(home)
	if e != nil {
		return e
	}
	if _, e = os.Stat(filepath.Join(home, "files/controller/state.json")); e != nil {
		return e
	}
	w, e := vault.Encrypt(dst, c.Password, c.Recipient)
	if e != nil {
		return e
	}
	gz := gzip.NewWriter(w)
	t := tar.NewWriter(gz)
	inv := Inventory{Guests: make(map[string]GuestRecord), Format: "DVE-HOST-1", Version: version, Created: time.Now().UTC(), Planned: c.SourceConfirmed}
	e = filepath.Walk(home, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(home, path)
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if !included(name) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		var link string
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
			if !guestLink(name) {
				if strings.HasPrefix(name, "files/controller/vms/") && strings.HasPrefix(link, "/data/app/") && strings.HasPrefix(filepath.Base(link), "libvm_") {
					return nil
				}
				return fmt.Errorf("external link requires explicit storage policy: %s", name)
			}
		} else if !info.IsDir() && !info.Mode().IsRegular() {
			if info.Mode()&os.ModeSocket != 0 || (info.Mode()&os.ModeNamedPipe != 0 && (transientApplePipe(name) || guestarchive.HostDiagnosticPipe(name))) {
				return nil
			}
			return fmt.Errorf("unsupported file %s", name)
		}
		h, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		h.Name = name
		if err = t.WriteHeader(h); err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			src, e := os.Open(path)
			if e != nil {
				return e
			}
			var config bytes.Buffer
			var out io.Writer = t
			id := guestDirectory(name)
			if id != "" {
				if info.Size() > 4<<20 {
					src.Close()
					return fmt.Errorf("guest settings too large")
				}
				out = io.MultiWriter(t, &config)
			}
			n, e := io.Copy(out, src)
			src.Close()
			if e != nil {
				return e
			}
			if n != info.Size() {
				return fmt.Errorf("source changed during export")
			}
			if id != "" {
				var spec protocol.InstanceSpec
				if protocol.CompatibleSettings(config.Bytes(), &spec) {
					inv.Guests[id] = describeGuest(config.Bytes(), spec)
				}
			}
			inv.Files++
			inv.Bytes += n
		}
		return nil
	})
	if e != nil {
		return e
	}
	if e = blockSources(t, &inv, c.ISCSI); e != nil {
		return e
	}
	if e = nfsFolders(t, &inv, c.NFS); e != nil {
		return e
	}
	if e = networkFolders(t, &inv, c.SMB); e != nil {
		return e
	}
	if e = external(t, &inv, c.Folders, c.MountOnly, c.Mounts); e != nil {
		return e
	}
	b, e := json.Marshal(inv)
	if e != nil {
		return e
	}
	if len(b) > 65536 {
		return fmt.Errorf("backup inventory too large")
	}
	if e = t.WriteHeader(&tar.Header{Name: "inventory.json", Mode: 0600, Size: int64(len(b))}); e != nil {
		return e
	}
	if _, e = t.Write(b); e != nil {
		return e
	}
	for _, close := range []func() error{t.Close, gz.Close, w.Close} {
		if e = close(); e != nil {
			return e
		}
	}
	return nil
}
func Restore(input, dest string, c Settings, budget int64) (Inventory, error) {
	var inv Inventory
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return inv, fmt.Errorf("restore requires a new destination")
	}
	file, e := os.Open(input)
	if e != nil {
		return inv, e
	}
	defer file.Close()
	return RestoreFrom(file, dest, c, budget)
}

// RestoreFrom stages only the expanded data and publishes after authenticated EOF.
func RestoreFrom(src io.Reader, dest string, c Settings, budget int64) (Inventory, error) {
	var inv Inventory
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return inv, fmt.Errorf("restore requires a new destination")
	}
	if budget <= 0 {
		return inv, ErrRestoreBudget
	}
	dec, e := vault.Decrypt(src, c.Password, c.Kit)
	if e != nil {
		return inv, e
	}
	gz, e := gzip.NewReader(dec)
	if e != nil {
		return inv, e
	}
	defer gz.Close()
	stage, e := os.MkdirTemp(filepath.Dir(dest), ".restore-host-")
	if e != nil {
		return inv, e
	}
	defer os.RemoveAll(stage)
	root, e := os.OpenRoot(stage)
	if e != nil {
		return inv, e
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	count := 0
	var total int64
	holes := holeAllowance
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return inv, e
		}
		if inv.Format != "" {
			return inv, fmt.Errorf("unexpected trailing content")
		}
		if h.Name == "inventory.json" && h.Typeflag == tar.TypeReg && h.Size <= 65536 {
			if e = json.NewDecoder(tr).Decode(&inv); e != nil {
				return inv, e
			}
			continue
		}
		name := h.Name
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || !included(name) {
			return inv, fmt.Errorf("invalid host archive entry")
		}
		sparse := c.SparseDisks && h.Typeflag == tar.TypeReg && vmDisk.MatchString(name)
		if budget < 512 {
			return inv, ErrRestoreBudget
		}
		budget -= 512
		if !sparse {
			if !chargeBlocks(&budget, h.Size) {
				return inv, ErrRestoreBudget
			}
		}

		switch h.Typeflag {
		case tar.TypeDir:
			e = root.Mkdir(name, 0700)
		case tar.TypeSymlink:
			if !guestLink(name) {
				return inv, fmt.Errorf("invalid host link")
			}
			e = root.Symlink(h.Linkname, name)
		case tar.TypeReg:
			dst, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, h.FileInfo().Mode().Perm()|0600)
			if err != nil {
				return inv, err
			}
			var n int64
			if sparse {
				n, err = restoreDisk(dst, tr, h.Size, &budget, &holes)
			} else {
				n, err = io.Copy(dst, tr)
			}
			ce := dst.Close()
			if err != nil {
				return inv, err
			}
			if ce != nil {
				return inv, ce
			}
			count++
			total += n
		default:
			return inv, fmt.Errorf("unsupported archive entry")
		}
		if e != nil {
			return inv, e
		}
	}
	if n, e := io.Copy(io.Discard, io.LimitReader(gz, 1)); n != 0 || e != nil || inv.Format != "DVE-HOST-1" || inv.Files != count || inv.Bytes != total {
		return inv, fmt.Errorf("incomplete host archive")
	}
	stateFile := "files/controller/state.json"
	data, e := root.ReadFile(stateFile)
	if e != nil {
		return inv, e
	}
	var state store.State
	if !store.DecodeState(data, &state) {
		return inv, ErrIncompatibleSettings
	}
	if c.SourceConfirmed {
		raw, err := root.ReadFile("files/agent/agent_state.json")
		if err != nil && !os.IsNotExist(err) {
			return inv, err
		}
		if err == nil && !protocol.CompatibleSettings(raw, &protocol.WorkerIdentity{}) {
			return inv, ErrIncompatibleSettings
		}
	}
	if c.SourceConfirmed && !inv.Planned {
		return inv, fmt.Errorf("access transfer was not approved at export")
	}
	if !c.SourceConfirmed {
		// Discard the controller identity, API grants and worker pairing. Android
		// creates a new local admin, TLS identity and pairing on first setup.
		state = store.State{ClusterName: state.ClusterName}
	}
	entries, err := os.ReadDir(filepath.Join(stage, "files/agent/instances"))
	if err != nil && !os.IsNotExist(err) {
		return inv, err
	}
	guestCount := 0
	ports := make(map[string]guestPorts)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := filepath.Join("files/agent/instances", entry.Name(), "config.json")
		b, err := root.ReadFile(name)
		if os.IsNotExist(err) {
			continue
		}
		var spec protocol.InstanceSpec
		if err != nil {
			return inv, err
		}
		if !protocol.CompatibleSettings(b, &spec) {
			return inv, ErrIncompatibleSettings
		}
		if err = inv.checkGuest(entry.Name(), b, spec); err != nil {
			return inv, err
		}
		guestCount++
		ports[entry.Name()] = savedPorts(spec)
		if c.SourceConfirmed {
			continue
		}
		spec.AutoStart = false
		spec.AutoUpdate = false
		for i := range spec.Ports {
			spec.Ports[i].LAN = 0
		}
		delete(spec.Env, "DVE_DNS_LAN")
		b, err = json.Marshal(spec)
		if err != nil {
			return inv, err
		}
		if err = root.WriteFile(name, b, 0600); err != nil {
			return inv, err
		}
	}
	inv.PortIssues = checkPorts(inv.Guests, ports)
	if inv.Guests != nil && guestCount != len(inv.Guests) {
		return inv, fmt.Errorf("incomplete guest inventory")
	}
	if !c.SourceConfirmed {
		for _, name := range []string{"files/controller/certs", "files/agent/agent_state.json", "files/agent/mac_state.saved", "shared_prefs/droidve_prefs.xml", "files/removable-volumes.json"} {
			if e = root.RemoveAll(name); e != nil {
				return inv, e
			}
		}
	}
	// An offline handover cannot know about grants withdrawn after export.
	if c.ResetSessionsAndTokens {
		state.Sessions = nil
		state.APITokens = nil
	}
	state.PairingTickets = nil
	data, e = json.Marshal(state)
	if e != nil {
		return inv, e
	}
	if e = root.WriteFile(stateFile, data, 0600); e != nil {
		return inv, e
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return inv, fmt.Errorf("destination appeared during restore")
	}
	return inv, os.Rename(stage, dest)
}
