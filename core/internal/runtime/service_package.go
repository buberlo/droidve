package runtime

import (
	"context"
	"fmt"
	"github.com/buberlo/droidve/internal/protocol"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// No package metadata supplied by the browser is executed. Resolve the
// pinned launch recipe and package digest from the worker binary.
func (a *PocketLinuxAdapter) installPackage(ctx context.Context, spec protocol.InstanceSpec, dir string, p protocol.ServicePackage) error {
	if p.Registry == "" && (spec.RootfsSHA256 != protocol.ServiceBaseSHA || a.cfg.ImageFetcher == nil) {
		return fmt.Errorf("package needs the verified Debian base")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, sub := range []string{"opt/package", "srv/files", "var/lib/" + p.ID} {
		if err = root.MkdirAll(sub, 0700); err != nil {
			return err
		}
	}
	script, err := p.Launcher()
	if err != nil {
		return err
	}
	if err = root.WriteFile("opt/droidve-launch", script, 0700); err != nil {
		return err
	}
	if p.Registry != "" {
		if p.ID == "pihole" {
			return installPiHole(root)
		}
		if p.ID == "home-assistant" {
			if len(spec.Ports) != 1 {
				return fmt.Errorf("Home Assistant needs one local HTTP port")
			}
			if err = installHomeHTTP(root, spec.Ports[0].Guest); err != nil {
				return err
			}
			if err = installHomeBlueprints(root); err != nil {
				return err
			}
			return installHomePython(root)
		}
		if p.ID == "audiobookshelf" {
			return a.installBooksNode(ctx, spec, dir, root)
		}
		return nil
	}
	if len(p.Debian) > 0 {
		body, e := p.Installer()
		if e != nil {
			return e
		}
		if e = root.WriteFile("opt/droidve-install", body, 0700); e != nil {
			return e
		}
		// Only the signed archive extraction uses guest UID emulation. The
		// long-lived service runs with the regular Android application UID.
		cmd := exec.CommandContext(ctx, a.cfg.RuntimeBin, "--root", dir, "--instance-id", spec.ID, "--cwd", "/", "--", "/bin/sh", "/opt/droidve-install")
		cmd.Dir = filepath.Dir(dir)
		cmd.Env = append(os.Environ(), "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C")
		cmd.WaitDelay = 5 * time.Second
		if _, err := cmd.Output(); err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				return fmt.Errorf("Debian installation failed: %w: %.600s", err, exit.Stderr)
			}
			return fmt.Errorf("Debian installation failed: %w", err)
		}
	}
	if p.URL == "" && len(p.Debian) > 0 {
		return nil
	}
	file, err := a.cfg.ImageFetcher(ctx, p.URL, p.SHA256, "arm64")
	if err != nil {
		return err
	}
	hash, err := FileSHA256(file)
	if err != nil || hash != p.SHA256 {
		return fmt.Errorf("package checksum mismatch")
	}
	return ExtractTarGz(file, filepath.Join(dir, "opt/package"))
}
