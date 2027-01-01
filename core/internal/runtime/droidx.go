package runtime

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/buberlo/droidve/internal/protocol"
	"github.com/klauspost/compress/zstd"
)

const droidXDiskBytes = 4 << 30
const droidXImageBytes = 1070596096

func (a *PocketLinuxAdapter) umlBinaries(spec protocol.InstanceSpec) (string, string, error) {
	if runtime.GOOS != "android" || runtime.GOARCH != "arm64" || os.Getpagesize() != 4096 || !filepath.IsAbs(a.cfg.RuntimeBin) {
		return "", "", fmt.Errorf("DroidX requires a 4 KiB page ARM64 Android worker with the UML module")
	}
	if spec.Adapter != AdapterPocketLinux || spec.RootfsSource != protocol.DroidXImage || spec.RootfsSHA256 != protocol.DroidXSHA || len(spec.Command) != 1 || spec.Command[0] != "droidx-uml" || len(spec.Ports) > 0 || spec.MemoryTargetMiB < 512 || spec.MemoryTargetMiB > 4096 {
		return "", "", fmt.Errorf("select the original DroidX template, 512–4096 MiB RAM and no published ports")
	}
	dir := filepath.Dir(a.cfg.RuntimeBin)
	kernel, stub := filepath.Join(dir, "libdveuml_kernel.so"), filepath.Join(dir, "libdveuml_stub.so")
	for _, file := range []string{kernel, stub} {
		if st, e := os.Stat(file); e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 {
			return "", "", fmt.Errorf("DroidX kernel module unavailable")
		}
	}
	return kernel, stub, nil
}

func (a *PocketLinuxAdapter) provisionDroidX(ctx context.Context, spec protocol.InstanceSpec, dir string) error {
	if _, _, e := a.umlBinaries(spec); e != nil {
		return e
	}
	if a.cfg.ImageFetcher == nil {
		return fmt.Errorf("DroidX image download unavailable")
	}
	if _, free := readDiskMB(dir); free < 3072 {
		return fmt.Errorf("free at least 3 GiB before installing DroidX")
	}
	file, e := a.cfg.ImageFetcher(ctx, protocol.DroidXImage, protocol.DroidXSHA, "arm64")
	if e != nil {
		return e
	}
	if digest, e := FileSHA256(file); e != nil || digest != protocol.DroidXSHA {
		return fmt.Errorf("DroidX image checksum mismatch")
	}
	src, e := os.Open(file)
	if e != nil {
		return e
	}
	defer src.Close()
	if err := unpackDroidX(ctx, src, dir, droidXImageBytes, droidXDiskBytes); err != nil {
		return err
	}
	if spec.Env["DVE_WINE"] == "1" {
		return a.stageWine(ctx, dir)
	}
	return nil
}

func unpackDroidX(ctx context.Context, src io.Reader, dir string, size, capacity int64) error {
	z, e := zstd.NewReader(src, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
	if e != nil {
		return e
	}
	defer z.Close()
	dst, e := os.OpenFile(filepath.Join(dir, "arch.img"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	complete := false
	defer func() {
		if !complete {
			os.Remove(dst.Name())
		}
	}()
	defer dst.Close()
	buf := make([]byte, 256<<10)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := z.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > size {
				return fmt.Errorf("oversized DroidX disk")
			}
			if _, e = dst.Write(buf[:n]); e != nil {
				return e
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if written != size || size > capacity {
		return fmt.Errorf("incomplete DroidX disk")
	}
	if e = dst.Truncate(capacity); e != nil {
		return e
	}
	if e = dst.Sync(); e != nil {
		return e
	}
	if e = dst.Close(); e != nil {
		return e
	}
	complete = true
	return nil
}

func (a *PocketLinuxAdapter) umlCommand(spec protocol.InstanceSpec, mi *managedInstance) (*exec.Cmd, error) {
	kernel, stub, e := a.umlBinaries(spec)
	if e != nil {
		return nil, e
	}
	disk := filepath.Join(mi.rootfsDir, "arch.img")
	if st, e := os.Lstat(disk); e != nil || !st.Mode().IsRegular() || st.Size() != droidXDiskBytes {
		return nil, fmt.Errorf("DroidX disk missing or invalid")
	}
	share := filepath.Join(mi.runtimeDir, "empty")
	setup := desktopLauncher
	if spec.Env["DVE_WINE"] == "1" {
		share = filepath.Join(mi.rootfsDir, "extras")
		setup = append(append([]byte{}, wineSetup...), desktopLauncher...)
	} else if err := os.MkdirAll(share, 0700); err != nil {
		return nil, err
	}
	if st, err := os.Lstat(share); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("invalid desktop share")
	}
	names := []string{"launcher-ready", "run.sh.new"}
	for _, app := range desktopApps {
		names = append(names, "ready-"+app, "launch-"+app)
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(share, name)); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	tmp := filepath.Join(share, "run.sh.new")
	if err := os.WriteFile(tmp, setup, 0600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, filepath.Join(share, "run.sh")); err != nil {
		return nil, err
	}
	cmd := exec.Command(kernel, "umid=dx", "stub_exe="+stub, fmt.Sprintf("mem=%dM", spec.MemoryTargetMiB), "ncpus=2", "seccomp=on", "ubd0="+disk, "root=/dev/ubda", "rootfstype=btrfs", "rootflags=compress=zstd:1", "rw", "hostfs="+share, "hostlink="+filepath.Join(mi.runtimeDir, "gui"), "ldroid.size=1280x720x96x30", "ldroid.gpu=0", "con=null", "con0=fd:0,fd:1", "console=tty0", "panic=-1", "systemd.unit=multi-user.target", "systemd.wants=console-getty.service", "systemd.show_status=yes", "systemd.mask=getty@tty1.service")
	cmd.Args = append(cmd.Args, "ldroid.run", "ldroid.stay")
	if spec.Env["DVE_WEB"] == "1" {
		dir := filepath.Join(mi.runtimeDir, "gui")
		cmd.Args = append(cmd.Args, "vec0:transport=bess,dst="+filepath.Join(dir, "net.sock")+",src="+filepath.Join(dir, "guest.sock"))
	}
	cmd.Dir = mi.runtimeDir
	cmd.Env = []string{"HOME=" + mi.runtimeDir, "TMPDIR=" + mi.runtimeDir, "TERM=xterm-256color", "PATH=/system/bin"}
	return cmd, nil
}

// Ask systemd for an orderly shutdown via the private UML management socket.
func shutdownUML(home string) error {
	dest := &net.UnixAddr{Name: filepath.Join(home, ".uml/dx/mconsole"), Net: "unixgram"}
	client, e := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: "", Net: "unixgram"})
	if e != nil {
		return e
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	var request [524]byte
	binary.LittleEndian.PutUint32(request[:4], 0xcafebabe)
	binary.LittleEndian.PutUint32(request[4:8], 2)
	binary.LittleEndian.PutUint32(request[8:12], 3)
	copy(request[12:], "cad")
	if _, e = client.WriteToUnix(request[:], dest); e != nil {
		return e
	}
	n, _, e := client.ReadFromUnix(request[:])
	if e != nil || n < 12 || binary.LittleEndian.Uint32(request[:4]) != 0 {
		return fmt.Errorf("UML shutdown was not acknowledged")
	}
	return nil
}
