package controller

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func windowsProfile(m *machine) error {
	switch m.Windows {
	case "":
		return nil
	case "XP":
		if m.Arch != "i386" || m.UEFI {
			return fmt.Errorf("XP profile requires x86 BIOS")
		}
	case "7":
		if m.Arch != "x86_64" || m.UEFI {
			return fmt.Errorf("Windows 7 profile requires x64 BIOS")
		}
	case "10":
		if m.Arch != "x86_64" || !m.UEFI || m.Disk < 32 {
			return fmt.Errorf("Windows 10 requires x64 UEFI and 32 GiB in this profile")
		}
	case "11":
		if (m.Arch != "aarch64" && m.Arch != "x86_64") || m.Disk < 64 || m.RAM < 4096 || !m.UEFI {
			return fmt.Errorf("Windows 11 requires ARM64 or x64, UEFI, 4096 MiB RAM and 64 GiB")
		}
	default:
		return fmt.Errorf("invalid Windows version")
	}
	if m.Auto && (m.Windows == "XP" || m.Windows == "7") {
		return fmt.Errorf("Legacy Windows profiles require manual installation")
	}
	return nil
}

func (h *vmHost) windowsFirmware(dir string, m machine) ([]string, error) {
	code, vars := "edk2-x86_64-code.fd", "edk2-i386-vars.fd"
	if m.Arch == "aarch64" {
		code, vars = "AAVMF_CODE.secboot.fd", "AAVMF_VARS.ms.fd"
	} else if m.Windows == "11" {
		code, vars = "edk2-x86_64-secure-code.fd", "OVMF_VARS_4M.ms.fd"
	}
	dst := filepath.Join(dir, "nvram.fd")
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		src, err := os.Open(filepath.Join(h.fw, vars))
		if err != nil {
			return nil, err
		}
		defer src.Close()
		tmp, err := os.CreateTemp(dir, ".vars")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		_, err = io.Copy(tmp, src)
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return nil, err
		}
		if err = os.Rename(tmp.Name(), dst); err != nil {
			return nil, err
		}
	}
	return []string{"-drive", "if=pflash,unit=0,format=raw,readonly=on,file=" + filepath.Join(h.fw, code), "-drive", "if=pflash,unit=1,format=raw,file=nvram.fd"}, nil
}

func startTPM(q *exec.Cmd) (*exec.Cmd, error) {
	dir := q.Dir
	if err := os.MkdirAll(filepath.Join(dir, "tpm"), 0700); err != nil {
		return nil, err
	}
	socket := filepath.Join(dir, "tpm.sock")
	os.Remove(socket)
	t := exec.Command(filepath.Join(dir, "swtpm"), "socket", "--tpm2", "--tpmstate", "dir=tpm", "--ctrl", "type=unixio,path=tpm.sock", "--terminate")
	// Android already applies its platform sandbox. The additional Linux
	// swtpm profile terminates this Android build at startup (SIGSYS).
	if runtime.GOOS == "android" {
		t.Args = append(t.Args, "--seccomp", "action=none")
	}
	t.Dir = dir
	t.Env = q.Env
	t.Stderr = q.Stderr
	t.Stdout = q.Stdout
	if err := t.Start(); err != nil {
		return nil, err
	}
	for i := 0; i < 100; i++ {
		if info, err := os.Stat(socket); err == nil && info.Mode()&os.ModeSocket != 0 {
			return t, nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Process.Kill()
	t.Wait()
	return nil, fmt.Errorf("TPM 2.0 did not start, check qemu.log")
}
