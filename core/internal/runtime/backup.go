package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/buberlo/droidve/internal/crypto"
	"github.com/buberlo/droidve/internal/guestarchive"
	"github.com/buberlo/droidve/internal/protocol"
)

var transferID = regexp.MustCompile("^[0-9a-f]{32}$")
var snapName = regexp.MustCompile("^snap-[0-9a-f]{10}$")
var guestName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$")

func (a *PocketLinuxAdapter) Backup(method string, p protocol.BackupChunk) (any, error) {
	if p.Offset < 0 || p.Offset > protocol.MaxBackupBytes {
		return nil, fmt.Errorf("invalid offset")
	}
	if method == "backup_read" {
		mi, ok := a.getManaged(p.Instance)
		if !ok || !snapName.MatchString(p.Snapshot) {
			return nil, fmt.Errorf("unknown snapshot")
		}
		f, err := os.Open(filepath.Join(mi.snapsDir, p.Snapshot+".tar.gz"))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		buf := make([]byte, protocol.BackupChunkSize)
		n, err := f.ReadAt(buf, p.Offset)
		if err != nil && err != io.EOF {
			return nil, err
		}
		return buf[:n], nil
	}
	if !transferID.MatchString(p.Transfer) {
		return nil, fmt.Errorf("invalid transfer")
	}
	file := filepath.Join(a.cfg.DataDir, ".import-"+p.Transfer)
	switch method {
	case "backup_abort":
		return nil, os.Remove(file)
	case "backup_write":
		if len(p.Data) == 0 || len(p.Data) > protocol.BackupChunkSize || p.Offset+int64(len(p.Data)) > protocol.MaxBackupBytes {
			return nil, fmt.Errorf("invalid backup chunk")
		}
		if _, free := readDiskMB(a.cfg.DataDir); free > 0 && free <= 512 {
			return nil, fmt.Errorf("insufficient space for backup")
		}
		flags := os.O_WRONLY | os.O_APPEND
		if p.Offset == 0 {
			flags |= os.O_CREATE | os.O_EXCL
		}
		f, err := os.OpenFile(file, flags, 0600)
		if err != nil {
			return nil, err
		}
		st, err := f.Stat()
		if err == nil && st.Size() != p.Offset {
			err = fmt.Errorf("out of order backup chunk")
		}
		if err == nil {
			_, err = f.Write(p.Data)
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return nil, err
	case "backup_commit":
		defer os.Remove(file)
		digest, err := FileSHA256(file)
		if err != nil || digest != p.Digest {
			return nil, fmt.Errorf("backup checksum mismatch")
		}
		return a.restoreCopy(file, p)
	}
	return nil, fmt.Errorf("unknown transfer operation")
}

// Never extract over an existing guest. The staging directory lives outside
// instances, so a crash cannot register a half-restored guest on restart.
func (a *PocketLinuxAdapter) restoreCopy(file string, p protocol.BackupChunk) (protocol.InstanceInfo, error) {
	var zero protocol.InstanceInfo
	if !guestName.MatchString(p.Name) || a.cfg.RuntimeBin == "" {
		return zero, fmt.Errorf("a valid guest name and PocketLinux are required")
	}
	dir, err := os.MkdirTemp(a.cfg.DataDir, ".restore-")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(dir)
	_, free := readDiskMB(dir)
	limit := int64(16 << 30)
	if free > 0 {
		limit = min(limit, (int64(free)-512)<<20)
	}
	if err = unpackBackup(file, dir, limit); err != nil {
		return zero, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	var spec protocol.InstanceSpec
	b, err := root.ReadFile("config.json")
	if err != nil || !protocol.CompatibleSettings(b, &spec) || spec.Adapter != AdapterPocketLinux || len(spec.Command) == 0 {
		return zero, fmt.Errorf("invalid Linux guest configuration")
	}
	if spec.Arch != "" && protocol.NormalizeArch(spec.Arch) != protocol.NormalizeArch(runtime.GOARCH) {
		return zero, fmt.Errorf("guest architecture does not match worker")
	}
	if p.ModelID != "" && spec.Appliance != "open-webui" {
		return zero, fmt.Errorf("model selection only applies to Open WebUI")
	}
	if spec.Appliance != "immich" && (p.PostgresID != "" || p.RedisID != "") {
		return zero, fmt.Errorf("database selection only applies to Immich")
	}
	if spec.Appliance == "gitea" {
		if p.Port < 1024 || p.Port > 65535 || len(spec.Ports) != 1 {
			return zero, fmt.Errorf("Gitea needs a free guest port from 1024 to 65535")
		}
		conf := "rootfs/var/lib/gitea/custom/conf/app.ini"
		raw, e := root.ReadFile(conf)
		if e != nil {
			return zero, fmt.Errorf("missing Gitea settings")
		}
		pattern := regexp.MustCompile("(?mi)^[ \\t]*HTTP_PORT[ \\t]*=[ \\t]*[0-9]+[ \\t]*$")
		if len(pattern.FindAll(raw, -1)) != 1 {
			return zero, fmt.Errorf("expected one HTTP_PORT in app.ini")
		}
		port := strconv.Itoa(p.Port)
		if err = root.WriteFile(conf, pattern.ReplaceAll(raw, []byte("HTTP_PORT = "+port)), 0600); err != nil {
			return zero, err
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		spec.Env["GITEA_HTTP_PORT"] = port
		spec.Ports = []protocol.PortMapping{{Name: "http", Guest: p.Port}}
	} else if spec.Appliance == "llama-cpp" {
		if p.Port < 1024 || p.Port > 65535 || len(spec.Ports) != 1 {
			return zero, fmt.Errorf("llama.cpp needs a free guest port from 1024 to 65535")
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		spec.Env["LLAMA_PORT"] = strconv.Itoa(p.Port)
		spec.Ports = []protocol.PortMapping{{Name: "http", Guest: p.Port}}
	} else if pkg, known := protocol.ServicePackages[spec.Appliance]; known {
		count := 1
		if pkg.ID == "adguardhome" || pkg.ID == "pihole" {
			count = 3
		}
		if p.Port < 1024 || p.Port > 65535 || len(spec.Ports) != count {
			return zero, fmt.Errorf("This service requires a free guest port")
		}
		if st, e := root.Stat("rootfs/var/lib/filebrowser/app.db"); spec.Appliance == "filebrowser" && (e != nil || !st.Mode().IsRegular() || st.Size() == 0) {
			return zero, fmt.Errorf("missing File Browser database")
		}
		if pkg.ID == "jellyfin" {
			if err = remapJellyfin(root, spec.Ports[0].Guest, p.Port); err != nil {
				return zero, err
			}
		}
		if pkg.ID == "home-assistant" {
			if err = remapHomeAssistant(root, spec.Ports[0].Guest, p.Port); err != nil {
				return zero, err
			}
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		delete(spec.Env, "DVE_INITIAL_PASSWORD")
		spec.Env["DVE_HTTP_PORT"] = strconv.Itoa(p.Port)
		spec.Ports = []protocol.PortMapping{{Name: "http", Guest: p.Port}}
		if pkg.Transport == "tcp" {
			spec.Ports[0].Name = pkg.ID
			spec.Ports[0].Protocol = "tcp"
		}
		if pkg.ID == "adguardhome" || pkg.ID == "pihole" {
			dns := p.Port + 2151
			if dns > 65535 {
				return zero, fmt.Errorf("DNS port out of range")
			}

			if pkg.ID == "adguardhome" {
				config := "rootfs/var/lib/adguardhome/AdGuardHome.yaml"
				raw, e := root.ReadFile(config)
				if e == nil {
					portLine := regexp.MustCompile("(?m)^([ ]+)port: [0-9]+$")
					section := regexp.MustCompile("(?m)^dns:\n(?:[ ]+[^\n]*\n)+")
					block := section.Find(raw)
					if len(portLine.FindAll(block, -1)) != 1 {
						return zero, fmt.Errorf("cannot safely remap DNS configuration")
					}
					changed := portLine.ReplaceAllString(string(block), "${1}port: "+strconv.Itoa(dns))
					if e = root.WriteFile(config, []byte(strings.Replace(string(raw), string(block), changed, 1)), 0600); e != nil {
						return zero, e
					}
				} else if !os.IsNotExist(e) {
					return zero, e
				}
			}
			delete(spec.Env, "DVE_DNS_LAN")
			spec.Env["DVE_DNS_PORT"] = strconv.Itoa(dns)
			spec.Ports = append(spec.Ports, protocol.PortMapping{Name: "dns", Protocol: "udp", Guest: dns}, protocol.PortMapping{Name: "dns", Protocol: "tcp", Guest: dns})
		}
	} else if len(spec.Ports) > 0 {
		return zero, fmt.Errorf("no safe port remapping for this template")
	}
	spec.ID = "vm-" + crypto.RandomHex(4)
	spec.Name = p.Name
	spec.AutoStart = false
	spec.AutoUpdate = false
	spec.CreatedAt = time.Now().UTC()
	for _, sub := range []string{"rootfs", "runtime", "data", "snapshots"} {
		if err = root.MkdirAll(sub, 0755); err != nil {
			return zero, err
		}
	}
	dest := filepath.Join(a.instRoot, spec.ID)
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return zero, fmt.Errorf("guest directory unavailable")
	}
	for _, other := range a.instances {
		other.mu.Lock()
		info := other.snapshotInfo()
		other.mu.Unlock()
		if info.ID == spec.ID || strings.EqualFold(info.Name, p.Name) {
			return zero, fmt.Errorf("guest already exists")
		}
		for _, port := range info.Ports {
			for _, requested := range spec.Ports {
				if requested.Guest > 0 && (port.Guest == requested.Guest || port.LAN == requested.Guest) {
					return zero, fmt.Errorf("port %d already assigned", requested.Guest)
				}
			}
		}
	}
	if spec.Appliance == "open-webui" {
		if spec.ModelID != "" && p.ModelID == "" {
			return zero, fmt.Errorf("select the restored llama.cpp service")
		}
		if p.ModelID != "" {
			if err = a.bindModel(&spec, p.ModelID); err != nil {
				return zero, err
			}
			const file = "rootfs/opt/droidve-launch"
			script, readErr := root.ReadFile(file)
			current, loadErr := protocol.ServicePackages["open-webui"].Launcher()
			if readErr != nil || loadErr != nil {
				return zero, fmt.Errorf("cannot verify Open WebUI launcher")
			}
			previous := bytes.Replace(current, []byte("${DVE_MODEL_PORT:-18001}"), []byte("18001"), 1)
			if bytes.Equal(script, previous) {
				if err = root.WriteFile(file, current, 0700); err != nil {
					return zero, err
				}
			} else if !bytes.Equal(script, current) {
				return zero, fmt.Errorf("custom Open WebUI launcher cannot be remapped")
			}
		}
	}
	if spec.Appliance == "immich" {
		// Resolve only worker-local instances while holding the inventory lock.
		// Never reuse database addresses from the archived application by default.
		pg, err := a.dependencyPort(p.PostgresID, "postgresql")
		if err != nil {
			return zero, err
		}
		cache, err := a.dependencyPort(p.RedisID, "redis")
		if err != nil {
			return zero, err
		}
		if pg == cache {
			return zero, fmt.Errorf("database ports overlap")
		}
		spec.PostgresID, spec.RedisID = p.PostgresID, p.RedisID
		spec.Env["DVE_PG_PORT"] = strconv.Itoa(pg)
		spec.Env["DVE_REDIS_PORT"] = strconv.Itoa(cache)
		delete(spec.Env, "DVE_REDIS_PASSWORD")
	}
	if err = saveInstanceConfig(dir, spec); err != nil {
		return zero, err
	}
	if err = os.Rename(dir, dest); err != nil {
		return zero, err
	}
	mi := a.newManaged(spec, dest)
	a.instances[spec.ID] = mi
	return mi.snapshotInfo(), nil
}

func unpackBackup(file, dir string, remaining int64) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	return unpackGuestTree(gz, dir, remaining)
}

func unpackGuestTree(gz io.Reader, dir string, remaining int64) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	for i := 0; i < 500000; i++ {
		h, err := tr.Next()
		if err == io.EOF {
			if n, e := io.Copy(io.Discard, io.LimitReader(gz, 1)); e != nil || n != 0 {
				return fmt.Errorf("invalid archive trailer")
			}
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		top, _, _ := strings.Cut(name, "/")
		if !filepath.IsLocal(name) || name != h.Name || (top != "rootfs" && top != "data" && name != "config.json") {
			return fmt.Errorf("invalid archive path")
		}
		remaining -= h.Size + 512
		if remaining < 0 || (name == "config.json" && (h.Size > 1<<20 || h.Typeflag != tar.TypeReg)) {
			return fmt.Errorf("invalid configuration or insufficient space")
		}
		mode := os.FileMode(h.Mode) & 0777
		switch h.Typeflag {
		case tar.TypeFifo:
			// Older snapshots can contain .NET process-local diagnostic pipes.
			if h.Size != 0 || !guestarchive.DiagnosticPipe(name) {
				return fmt.Errorf("unsupported archive entry")
			}
			continue
		case tar.TypeDir:
			err = root.Mkdir(name, mode|0700)
		case tar.TypeReg:
			var dst *os.File
			dst, err = root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0600)
			if err == nil {
				_, err = io.Copy(dst, tr)
				if e := dst.Close(); err == nil {
					err = e
				}
			}
		case tar.TypeSymlink:
			if top == name {
				return fmt.Errorf("invalid root link")
			}
			err = root.Symlink(h.Linkname, name)
		default:
			return fmt.Errorf("unsupported archive entry")
		}
		if err != nil {
			return err
		}
	}
	return fmt.Errorf("too many files")
}

// Caller holds a.mu so a dependency cannot disappear before publication.
func (a *PocketLinuxAdapter) dependencyPort(id, appliance string) (int, error) {
	mi := a.instances[id]
	if mi != nil {
		mi.mu.Lock()
		defer mi.mu.Unlock()
		if mi.spec.Appliance == appliance && len(mi.spec.Ports) == 1 {
			port := mi.spec.Ports[0].Guest
			if port >= 1024 && port <= 65535 {
				return port, nil
			}
		}
	}
	return 0, fmt.Errorf("select a %s instance on this worker", appliance)
}

// Remap only the HTTP block written by DroidVE. Leave unrelated user YAML intact.
func remapHomeAssistant(root *os.Root, oldPort, newPort int) error {
	stored, err := restoreHomeHTTP(root, oldPort, newPort)
	if err != nil {
		return err
	}
	const file = "rootfs/var/lib/home-assistant/configuration.yaml"
	data, err := root.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	} // First launch creates the configuration.
	if err != nil {
		return err
	}
	http := regexp.MustCompile("(?m)^http:[^\n]*(?:\n[ \t]+[^\n]*)*")
	blocks := http.FindAllIndex(data, -1)
	if stored && len(blocks) == 0 {
		return nil
	}
	if len(blocks) != 1 {
		return fmt.Errorf("expected one Home Assistant HTTP section")
	}
	start, end := blocks[0][0], blocks[0][1]
	base := "http:\n  server_host: 127.0.0.1\n  server_port: "
	if string(data[start:end]) != base+strconv.Itoa(oldPort) {
		return fmt.Errorf("cannot safely remap custom Home Assistant HTTP settings")
	}
	updated := append([]byte{}, data[:start]...)
	updated = append(updated, base+strconv.Itoa(newPort)...)
	updated = append(updated, data[end:]...)
	return root.WriteFile(file, updated, 0600)
}
