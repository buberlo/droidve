package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Run in the controller's actual security domain. Never touch an installer,
// saved TPM state, guest volume or a guest's writable firmware variables.
func (h *vmHost) checkWindowsBoard(w http.ResponseWriter, r *http.Request) {
	if !h.boardMu.TryLock() {
		writeError(w, 409, "Hardware check already running")
		return
	}
	defer h.boardMu.Unlock()
	if runtime.GOARCH != "arm64" {
		writeError(w, 400, "Requires an ARM64 controller")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	err := h.windowsBoard(ctx)
	if err != nil {
		writeError(w, 422, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"kvm": true})
}

func (h *vmHost) windowsBoard(ctx context.Context) error {
	dir, err := os.MkdirTemp(h.root, ".board-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err = h.linkQEMU(dir); err != nil {
		return err
	}
	fw, err := h.windowsFirmware(dir, machine{Arch: "aarch64", Windows: "11", UEFI: true})
	if err != nil {
		return fmt.Errorf("Windows UEFI files unavailable")
	}
	args := []string{"-L", h.fw, "-machine", "virt", "-accel", "kvm", "-cpu", "host", "-smp", "2", "-m", "4096", "-S", "-nodefaults", "-display", "none", "-nic", "none", "-monitor", "none", "-serial", "none", "-qmp", "stdio",
		"-device", "ramfb", "-device", "qemu-xhci", "-device", "usb-tablet", "-device", "usb-kbd",
		"-blockdev", "driver=null-co,node-name=osdisk,size=68719476736", "-device", "nvme,drive=osdisk,serial=DVEProbe",
		"-chardev", "socket,id=tpmchar,path=tpm.sock", "-tpmdev", "emulator,id=tpm0,chardev=tpmchar", "-device", "tpm-tis-device,tpmdev=tpm0"}
	q := exec.CommandContext(ctx, filepath.Join(dir, "qemu-system-aarch64"), append(args, fw...)...)
	q.Dir = dir
	q.Env = []string{"LD_LIBRARY_PATH=" + dir, "HOME=" + dir, "TMPDIR=" + dir, "PATH=/system/bin"}
	tpm, err := startTPM(q)
	if err != nil {
		return fmt.Errorf("TPM 2.0 initialization failed")
	}
	defer func() { tpm.Process.Kill(); tpm.Wait() }()
	q.Stdin = strings.NewReader("{\"execute\":\"qmp_capabilities\"}\n{\"execute\":\"query-kvm\",\"id\":\"check\"}\n{\"execute\":\"quit\"}\n")
	out, err := q.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if reason := probeKVM(); reason != nil {
			return fmt.Errorf("TPM ready. QEMU could not initialize KVM. %w. Windows did not boot.", reason)
		}
		return fmt.Errorf("QEMU could not initialize the Windows ARM64 board")
	}
	return confirmKVM(out)
}

func confirmKVM(out []byte) error {
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var msg struct {
			ID     string
			Result struct{ Present, Enabled bool } `json:"return"`
			Error  json.RawMessage
		}
		if dec.Decode(&msg) != nil || msg.Error != nil {
			break
		}
		if msg.ID == "check" && msg.Result.Present && msg.Result.Enabled {
			return nil
		}
	}
	return fmt.Errorf("QEMU did not confirm active KVM")
}
