package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

type machine struct {
	Paused          bool
	Windows         string
	Name, Arch, ISO string
	Storage, Volume string
	RAM, Disk       int
	UEFI            bool
	Auto            bool
	Running         bool   `json:",omitempty"`
	Error           string `json:",omitempty"`
}
type vmHost struct {
	boardMu  sync.Mutex
	ntMu     sync.Mutex
	verifyMu sync.Mutex
	mediaMu  sync.RWMutex
	attached map[string]string
	paused   map[string]bool
	peers    map[string]int
	sync.Mutex
	root, fw, bin string
	procs         map[string]*exec.Cmd
	console       map[string]consoleLease
	sharedFiles   map[string]bool
	audioFeeds    map[string]chan []byte
	listening     map[string]bool
	errors        map[string]string
}

var isoName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\\.[iI][sS][oO]$")
var vmName = regexp.MustCompile("^[a-f0-9]{16}$")

func newVMHost(data string) http.Handler {
	h := &vmHost{root: filepath.Join(data, "vms"), fw: os.Getenv("DROIDVE_QEMU"), bin: os.Getenv("DROIDVE_BIN"), procs: map[string]*exec.Cmd{}, console: map[string]consoleLease{}, errors: map[string]string{}}
	h.attached = make(map[string]string)
	h.paused = map[string]bool{}
	h.peers = map[string]int{}
	h.audioFeeds = map[string]chan []byte{}
	h.listening = map[string]bool{}
	os.MkdirAll(filepath.Join(h.root, "media"), 0700)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/vms/", h.list)
	mux.HandleFunc("GET /api/v1/vms/nt/scratch", h.ntScratch)
	mux.HandleFunc("GET /api/v1/vms/native/{id}/screen", h.nativeScreen)
	mux.HandleFunc("POST /api/v1/vms/native/{id}/files/{op}/{name}", h.nativeFiles)
	mux.HandleFunc("GET /api/v1/vms/storage/exports/{label}", h.bridge)
	mux.HandleFunc("POST /api/v1/vms/storage/connect", h.connectShare)
	mux.HandleFunc("POST /api/v1/vms/check/windows11", h.checkWindowsBoard)
	mux.HandleFunc("POST /api/v1/vms/create", h.create)
	mux.HandleFunc("POST /api/v1/vms/download", h.download)
	mux.HandleFunc("POST /api/v1/vms/store/verify", h.verifyStore)
	mux.HandleFunc("POST /api/v1/vms/media/check-debian", h.checkDebian)
	mux.HandleFunc("POST /api/v1/vms/media/share", h.shareMedia)
	mux.HandleFunc("PUT /api/v1/vms/media/{iso}", h.upload)
	mux.HandleFunc("DELETE /api/v1/vms/media/{iso}", h.removeMedia)
	mux.HandleFunc("POST /api/v1/vms/{id}/{action}", h.action)
	mux.HandleFunc("GET /api/v1/vms/{id}/console", h.vnc)
	mux.HandleFunc("GET /api/v1/vms/{id}/serial", h.vnc)
	mux.HandleFunc("GET /api/v1/vms/{id}/audio", h.audio)
	mux.HandleFunc("POST /api/v1/vms/{id}/exchange/{op}/{name}", h.exchange)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != "https://"+r.Host {
			writeError(w, 403, "Invalid origin")
			return
		}
		if r.Method != "GET" && r.Header.Get("X-DroidVE") != "1" {
			writeError(w, 403, "Missing request header")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func (h *vmHost) read(id string) (m machine, err error) {
	if !vmName.MatchString(id) {
		return m, os.ErrInvalid
	}
	b, err := os.ReadFile(filepath.Join(h.root, id, "vm.json"))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	return
}
func kvmBlock(host, guest string, probe func() error) string {
	switch {
	case host == "arm64" && guest == "aarch64":
	case host == "amd64" && (guest == "x86_64" || guest == "i386"):
	default:
		return fmt.Sprintf("KVM cannot run %s guests on %s", guest, host)
	}
	if err := probe(); err != nil {
		return err.Error()
	}
	return ""
}

func (h *vmHost) list(w http.ResponseWriter, r *http.Request) {
	h.Lock()
	defer h.Unlock()
	machines := map[string]machine{}
	media := []string{}
	architectures := map[string]string{}
	sizes := map[string]int64{}
	entries, _ := os.ReadDir(h.root)
	for _, e := range entries {
		if m, err := h.read(e.Name()); err == nil {
			m.Running = h.procs[e.Name()] != nil
			m.Paused = h.paused[e.Name()]
			// A one-shot installer remains attached until this process exits.
			if m.Running && h.attached[e.Name()] != "" {
				m.ISO = h.attached[e.Name()]
			}
			m.Error = h.errors[e.Name()]
			if !m.Running && m.Error == "" {
				if _, err := os.Stat(filepath.Join(h.root, e.Name(), "running")); err == nil {
					m.Error = "The controller lost this VM before confirming shutdown. Check the disk before restarting. Automatic partitioning will not be repeated."
				}
			}
			machines[e.Name()] = m
		}
	}
	entries, _ = os.ReadDir(filepath.Join(h.root, "media"))
	for _, e := range entries {
		if isoName.MatchString(e.Name()) {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			sizes[e.Name()] = info.Size()
			media = append(media, e.Name())
			architectures[e.Name()] = opticalArch(filepath.Join(h.root, "media", e.Name()))
		}
	}
	_, err := os.Stat(filepath.Join(h.fw, "links"))
	labels := []string{}
	for label := range h.peers {
		labels = append(labels, label)
	}
	roots := storageRoots()
	targets, issues := h.storageReport(machines, roots)
	for label := range roots {
		labels = append(labels, label)
	}
	blocks := map[string]string{}
	for _, arch := range []string{"aarch64", "x86_64", "i386"} {
		blocks[arch] = kvmBlock(runtime.GOARCH, arch, probeKVM)
	}
	localNode, native := nativeInventory(os.Getenv("DROIDVE_MODULES"), time.Now())
	writeJSON(w, 200, map[string]any{"localNode": localNode, "native": native, "kvmBlocks": blocks, "storage": labels, "diskTargets": targets, "diskIssues": issues, "exports": h.peers, "machines": machines, "media": media, "mediaBytes": sizes, "architectures": architectures, "available": h.fw != "" && err == nil})
}
func (h *vmHost) upload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("iso")
	if !isoName.MatchString(name) {
		writeError(w, 400, "Invalid ISO name")
		return
	}
	dir := filepath.Join(h.root, "media")
	target := filepath.Join(dir, name)
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		writeError(w, 409, "ISO already exists")
		return
	}
	f, err := os.CreateTemp(dir, ".upload-")
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	defer os.Remove(f.Name())
	digest := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, digest), http.MaxBytesReader(w, r.Body, 16<<30))
	if expected := r.Header.Get("X-ISO-SHA256"); err == nil && expected != "" && expected != fmt.Sprintf("%x", digest.Sum(nil)) {
		f.Close()
		writeError(w, 400, "ISO checksum mismatch")
		return
	}
	var magic [5]byte
	if err == nil {
		_, err = f.ReadAt(magic[:], 32769)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil || string(magic[:]) != "CD001" && string(magic[:]) != "BEA01" {
		writeError(w, 400, "Invalid or incomplete optical image")
		return
	}
	items, checkErr := trustedImages()
	if checkErr != nil {
		writeError(w, 500, "Invalid image store signature")
		return
	}
	for _, item := range items {
		if item.Kind == "ISO" && item.Name == name && item.Digest != fmt.Sprintf("%x", digest.Sum(nil)) {
			writeError(w, 400, "File differs from the signed image with this name")
			return
		}
	}
	h.Lock()
	defer h.Unlock()
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		writeError(w, 409, "ISO already exists")
		return
	}
	if err = os.Rename(f.Name(), target); err != nil {
		writeError(w, 409, err.Error())
		return
	}
	w.Header().Set("X-ISO-SHA256", fmt.Sprintf("%x", digest.Sum(nil)))
	writeJSON(w, 201, name)
}
func saveVM(dir string, m machine) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "vm.tmp")
	if err = os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "vm.json"))
}
func (h *vmHost) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		machine
		Password string
	}
	if decodeJSON(r, &input) != nil {
		writeError(w, 400, "Invalid VM request")
		return
	}
	h.mediaMu.RLock()
	defer h.mediaMu.RUnlock()
	m := input.machine
	if m.Auto && m.Storage != "" {
		writeError(w, 400, "Automatic setup requires an internal disk")
		return
	}
	if err := windowsProfile(&m); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if len(m.Name) < 1 || len(m.Name) > 64 || !isoName.MatchString(m.ISO) || m.RAM < 256 || m.RAM > 6144 || m.Disk < 1 || m.Disk > 256 || (m.Arch != "aarch64" && m.Arch != "i386" && m.Arch != "x86_64") || m.Arch == "i386" && m.UEFI {
		writeError(w, 400, "Invalid VM configuration")
		return
	}
	if _, err := os.Stat(filepath.Join(h.root, "media", m.ISO)); err != nil {
		writeError(w, 400, "Missing ISO")
		return
	}
	if !h.compatibleISO(m) {
		writeError(w, 400, "Installer does not match the selected OS or CPU")
		return
	}
	m.Error = ""
	m.Running = false
	m.Paused = false
	id := fmt.Sprintf("%x", randBytesVM())
	dir := filepath.Join(h.root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	m.Volume = ""
	if volumeName.MatchString(m.Storage) {
		if err := h.reservePeer(dir, m); err != nil {
			os.RemoveAll(dir)
			writeError(w, 409, err.Error())
			return
		}
		writeJSON(w, 201, id)
		return
	}
	path, err := h.diskPath(id, &m, true)
	if err != nil {
		os.RemoveAll(dir)
		writeError(w, 400, err.Error())
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		err = f.Truncate(int64(m.Disk) << 30)
		if err == nil {
			err = f.Sync()
		}
		f.Close()
	}
	if err == nil && m.Auto {
		if m.Windows != "" {
			err = prepareWindows(dir, m)
		} else {
			err = prepareDebian(dir, m, input.Password)
		}
	}
	if err == nil {
		err = saveVM(dir, m)
	}
	if err != nil {
		if f != nil {
			os.Remove(path)
		}
		os.RemoveAll(dir)
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, id)
}
func randBytesVM() []byte { var b [8]byte; rand.Read(b[:]); return b[:] }

// The child inherits this lock. A replacement controller must not modify
// a disk or its configuration while an earlier QEMU process still owns it.
func lockMachine(dir string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(dir, "host.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("VM is still owned by another process")
	}
	return lock, nil
}

func (h *vmHost) action(w http.ResponseWriter, r *http.Request) {
	h.Lock()
	defer h.Unlock()
	id := r.PathValue("id")
	m, err := h.read(id)
	if err != nil {
		writeError(w, 404, "Unknown VM")
		return
	}
	dir := filepath.Join(h.root, id)
	cmd := h.procs[id]
	switch r.PathValue("action") {
	case "pause", "resume", "shutdown", "reset":
		err = h.control(id, m, r.PathValue("action"))
	case "stop":
		if cmd == nil {
			err = fmt.Errorf("already stopped")
		} else {
			err = cmd.Process.Signal(syscall.SIGTERM)
		}
	case "start", "delete", "eject", "insert":
		if cmd != nil {
			err = fmt.Errorf("stop VM first")
			break
		}
		lock, lockErr := lockMachine(dir)
		if lockErr != nil {
			err = lockErr
			break
		}
		defer lock.Close()
		switch r.PathValue("action") {
		case "start":
			err = h.start(id, m, lock)
		case "delete":
			err = os.RemoveAll(dir)
			delete(h.errors, id)
		case "insert":
			var input struct{ ISO string }
			if m.Auto || m.ISO != "" || decodeJSON(r, &input) != nil || !isoName.MatchString(input.ISO) {
				err = fmt.Errorf("eject the current installer and choose a valid ISO")
				break
			}
			if info, statErr := os.Lstat(filepath.Join(h.root, "media", input.ISO)); statErr != nil || !info.Mode().IsRegular() {
				err = fmt.Errorf("installer unavailable")
				break
			}
			m.ISO = input.ISO
			if !h.compatibleISO(m) {
				err = fmt.Errorf("installer does not match the selected OS or CPU")
				break
			}
			err = saveVM(dir, m)
		case "eject":
			if m.Auto {
				err = fmt.Errorf("automatic installation still pending")
				break
			}
			m.ISO = ""
			err = saveVM(dir, m)
		}
	default:
		err = fmt.Errorf("unknown operation")
	}
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, true)
}
func (h *vmHost) start(id string, m machine, lock *os.File) error {
	if block := kvmBlock(runtime.GOARCH, m.Arch, probeKVM); block != "" {
		return fmt.Errorf("%s. Software emulation is disabled", block)
	}
	if err := h.checkSignedISO(m.ISO); err != nil {
		return err
	}
	installer := m.ISO
	dir := filepath.Join(h.root, id)
	if err := h.linkQEMU(dir); err != nil {
		return err
	}
	args := []string{"-L", h.fw, "-accel", "kvm", "-cpu", "host", "-smp", "2", "-m", fmt.Sprint(m.RAM), "-display", "none", "-vnc", "unix:vnc", "-qmp", "unix:monitor,server=on,wait=off", "-chardev", "socket,id=tty,path=serial,server=on,wait=off,logfile=serial.log", "-serial", "chardev:tty", "-netdev", "user,id=n", "-device", "qemu-xhci", "-device", "usb-tablet", "-device", "usb-kbd"}
	disk, err := h.drive(id, &m)
	if err != nil {
		return err
	}

	if m.Windows != "" && m.UEFI {
		firmware, err := h.windowsFirmware(dir, m)
		if err != nil {
			return err
		}
		args = append(args, firmware...)
	}
	if m.Windows == "11" {
		dev := "tpm-crb"
		if m.Arch == "aarch64" {
			dev = "tpm-tis-device"
		}
		args = append(args, "-chardev", "socket,id=tpmchar,path=tpm.sock", "-tpmdev", "emulator,id=tpm0,chardev=tpmchar", "-device", dev+",tpmdev=tpm0")
	}
	if m.Arch == "aarch64" {
		// The Windows ARM64 boot manager stalls before loading WinPE with
		// virtio-gpu-pci. ramfb provides a firmware framebuffer without a driver.
		display := "virtio-gpu-pci"
		if m.Windows == "11" {
			display = "ramfb"
		}
		args = append(args, "-machine", "virt", "-device", display, "-device", "virtio-net-pci,netdev=n,romfile=")
		if m.Windows == "" {
			args = append(args, "-bios", filepath.Join(h.fw, "edk2-aarch64-code.fd"), "-drive", disk+",if=virtio", "-device", "virtio-scsi-pci")
		} else {
			args = append(args, "-drive", disk+",if=none,id=osdisk", "-device", "nvme,drive=osdisk,serial=DVE"+id)
		}
	} else {
		board := "pc"
		if m.Windows == "11" {
			board = "q35,smm=on"
			args = append(args, "-global", "driver=cfi.pflash01,property=secure,value=on")
		}
		args = append(args, "-machine", board, "-device", "e1000,netdev=n,romfile=", "-drive", disk+",if=ide")
		if m.UEFI && m.Windows == "" {
			args = append(args, "-bios", filepath.Join(h.fw, "edk2-x86_64-code.fd"))
		}
	}
	if m.ISO != "" {
		iso := "../media/" + m.ISO
		if m.Arch == "aarch64" {
			cd := "scsi-cd"
			if m.Windows != "" {
				cd = "usb-storage"
			}
			args = append(args, "-drive", "file="+iso+",media=cdrom,format=raw,if=none,id=cd,readonly=on", "-device", cd+",drive=cd,bootindex=1")
		} else {
			args = append(args, "-cdrom", iso, "-boot", "once=d")
		}
	}
	args = append(args, "-device", "virtio-serial-pci", "-chardev", "socket,id=exchange,path=exchange,server=on,wait=off", "-device", "virtserialport,chardev=exchange,name=org.droidve.exchange")
	for _, n := range []string{"monitor", "vnc", "serial", "exchange"} {
		os.Remove(filepath.Join(dir, n))
	}
	log, err := os.OpenFile(filepath.Join(dir, "qemu.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(filepath.Join(dir, "qemu-system-"+m.Arch), args...)
	cmd.Dir = dir
	cmd.Env = []string{"LD_LIBRARY_PATH=" + dir, "HOME=" + dir, "TMPDIR=" + dir, "PATH=/system/bin"}
	audioIn, audioOut, err := os.Pipe()
	if err != nil {
		return err
	}
	defer audioOut.Close()
	cmd.ExtraFiles = []*os.File{audioOut, lock}
	cmd.Args = append(cmd.Args, "-audiodev", "wav,id=sound,path=/proc/self/fd/3,out.frequency=44100,out.channels=2,out.format=s16", "-device", "intel-hda", "-device", "hda-output,audiodev=sound")
	cmd.Stdout = log
	cmd.Stderr = log
	if m.Auto {
		if err = checkBlank(dir, m); err != nil {
			audioIn.Close()
			return err
		}
		if m.Windows != "" {
			cmd.Args = append(cmd.Args, "-drive", "file=fat:answers,format=raw,if=none,id=answers,readonly=on", "-device", "usb-storage,drive=answers,removable=on")
		} else {
			cmd.Args = append(cmd.Args, "-kernel", "linux", "-initrd", "initrd", "-append", "auto=true priority=critical hostname=droidve domain=local netcfg/disable_autoconfig=true netcfg/enable=false console=tty0 --- console=tty0")
		}
	}
	verifyBoot := m.Auto || m.Windows == "11"
	if verifyBoot {
		cmd.Args = append(cmd.Args, "-S")
	}
	var tpm *exec.Cmd
	if m.Windows == "11" {
		tpm, err = startTPM(cmd)
		if err != nil {
			audioIn.Close()
			return err
		}
	}
	marker := filepath.Join(dir, "running")
	_, priorMarker := os.Stat(marker)
	if err = os.WriteFile(marker, []byte(installer), 0600); err == nil {
		err = cmd.Start()
	}
	done := make(chan struct{})
	var waitErr error
	if err == nil {
		go func() { waitErr = cmd.Wait(); close(done) }()
		if verifyBoot {
			if err = awaitBoot(dir, m, done); err != nil {
				cmd.Process.Kill()
				<-done
			}
		}
	}
	if err != nil {
		if os.IsNotExist(priorMarker) {
			os.Remove(marker)
		}
		if tpm != nil {
			tpm.Process.Kill()
			tpm.Wait()
		}
		audioIn.Close()
		return err
	}
	frames := make(chan []byte)
	h.audioFeeds[id] = frames
	go drainPCM(audioIn, frames)
	h.procs[id] = cmd
	h.attached[id] = installer
	delete(h.errors, id)
	if m.Storage != "" && !volumeName.MatchString(m.Storage) {
		go h.watchVolume(id, m, cmd, done)
	}
	go func() {
		<-done
		err := waitErr
		if tpm != nil {
			tpm.Process.Signal(syscall.SIGTERM)
			tpm.Wait()
		}
		os.Remove(filepath.Join(dir, "linux"))
		os.Remove(filepath.Join(dir, "initrd"))
		os.RemoveAll(filepath.Join(dir, "answers"))
		h.Lock()
		defer h.Unlock()
		os.Remove(marker)
		delete(h.procs, id)
		delete(h.attached, id)
		delete(h.paused, id)
		delete(h.audioFeeds, id)
		delete(h.errors, id)
		if err != nil {
			b, _ := os.ReadFile(filepath.Join(dir, "qemu.log"))
			h.errors[id] = err.Error() + " " + string(b[:min(1024, len(b))])
		}
	}()
	return nil
}

type consoleLease struct {
	owner [32]byte
	done  chan struct{}
}

func consoleOwner(r *http.Request) [32]byte {
	cookie, _ := r.Cookie(sessionCookieName)
	var session string
	if cookie != nil {
		session = cookie.Value
	}
	return sha256.Sum256([]byte(session + "\x00" + r.Header.Get("Authorization") + "\x00" + r.URL.Query().Get("token")))
}

func (h *vmHost) vnc(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.Lock()
	if h.procs[id] == nil || h.console[id].done != nil {
		h.Unlock()
		writeError(w, 409, "Console unavailable")
		return
	}
	lease := consoleLease{consoleOwner(r), make(chan struct{})}
	h.console[id] = lease
	h.Unlock()
	defer func() { h.Lock(); close(lease.done); delete(h.console, id); h.Unlock() }()
	socket := "vnc"
	if strings.HasSuffix(r.URL.Path, "/serial") {
		socket = "serial"
	}
	c, err := net.DialTimeout("unix", filepath.Join(h.root, id, socket), 2*time.Second)
	if err != nil {
		writeError(w, 503, err.Error())
		return
	}
	defer c.Close()
	up := websocket.Upgrader{Subprotocols: []string{"binary"}}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	defer watchConsole(r, ws)()
	ws.SetReadLimit(8 << 20)
	if socket == "serial" {
		if f, err := os.Open(filepath.Join(h.root, id, "serial.log")); err == nil {
			if info, err := f.Stat(); err == nil {
				f.Seek(max(0, info.Size()-32768), io.SeekStart)
			}
			buf, _ := io.ReadAll(io.LimitReader(f, 32768))
			f.Close()
			if ws.WriteMessage(websocket.BinaryMessage, buf) != nil {
				return
			}
		}
	}
	go func() {
		defer ws.Close()
		b := make([]byte, 65536)
		for {
			n, err := c.Read(b)
			if n > 0 && ws.WriteMessage(websocket.BinaryMessage, b[:n]) != nil {
				return
			}
			if err != nil {
				return
			}
		}
	}()
	for {
		kind, reader, err := ws.NextReader()
		if err != nil || kind != websocket.BinaryMessage {
			return
		}
		if _, err = io.Copy(c, reader); err != nil {
			return
		}
	}
}

func (h *vmHost) linkQEMU(dir string) error {
	links, err := os.ReadFile(filepath.Join(h.fw, "links"))
	if err != nil || h.fw == "" {
		return fmt.Errorf("QEMU runtime missing")
	}

	for _, line := range strings.Split(string(links), "\n") {
		v := strings.Fields(line)
		if len(v) != 2 {
			continue
		}
		link := filepath.Join(dir, v[0])
		os.Remove(link)
		if err = os.Symlink(filepath.Join(h.bin, v[1]), link); err != nil {
			return err
		}
	}
	return nil
}
