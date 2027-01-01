package runtime

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Built against the guest's shared OpenSSL. See homeassistant/README.md.
//
//go:embed homeassistant/cryptography-50.0.2-cp314-abi3-linux_aarch64.whl
var homeWheel []byte

//go:embed homeassistant/dependency-licenses.zip
var homeLicenses []byte

func installHomePython(root *os.Root) error {
	if fmt.Sprintf("%x", sha256.Sum256(homeWheel)) != "7c4868dfa4279fc35906234b48f5651dd291517efc51c9f94ee66b3542d12022" {
		return fmt.Errorf("unexpected Home Assistant wheel checksum")
	}
	wheel, err := zip.NewReader(bytes.NewReader(homeWheel), int64(len(homeWheel)))
	if err != nil {
		return err
	}
	const target = "opt/ha-python"
	if err = root.Mkdir(target, 0700); err != nil {
		return err
	}
	dest, err := root.OpenRoot(target)
	if err != nil {
		return err
	}
	defer dest.Close()
	for _, part := range wheel.File {
		if !part.Mode().IsRegular() || !filepath.IsLocal(part.Name) {
			return fmt.Errorf("invalid Python package entry")
		}
		if err = dest.MkdirAll(filepath.Dir(part.Name), 0700); err != nil {
			return err
		}
		f, e := part.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(f)
		f.Close()
		if e != nil {
			return e
		}
		if err = dest.WriteFile(part.Name, data, 0600); err != nil {
			return err
		}
	}
	return dest.WriteFile("dependency-licenses.zip", homeLicenses, 0600)
}

// Home Assistant 2026.12 imports YAML into its version 3.2 HTTP store.
// Start with an explicit loopback configuration: an unconfirmed YAML import
// can revert to a wildcard listener and the default port after five minutes.
const homeHTTP = "var/lib/home-assistant/.storage/http"

func installHomeHTTP(root *os.Root, port int) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("invalid Home Assistant port")
	}
	if err := root.MkdirAll(filepath.Dir(homeHTTP), 0700); err != nil {
		return err
	}
	stable := map[string]any{
		"server_port": port, "server_host": []string{"127.0.0.1"},
		"cors_allowed_origins":     []string{"https://cast.home-assistant.io"},
		"login_attempts_threshold": -1, "ip_ban_enabled": true, "ssl_profile": "intermediate_v6",
		"use_x_frame_options": true, "ssl_peer_certificate_remote": false,
		"created_at": time.Now().UTC().Format(time.RFC3339Nano), "error": nil, "error_message": nil,
	}
	data, err := json.Marshal(map[string]any{"key": "http", "version": 3, "minor_version": 2, "data": map[string]any{"stable": stable, "pending": nil, "yaml_migration_done": true}})
	if err != nil {
		return err
	}
	f, err := root.OpenFile(homeHTTP, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func restoreHomeHTTP(root *os.Root, oldPort, newPort int) (bool, error) {
	const file = "rootfs/" + homeHTTP
	raw, err := root.ReadFile(file)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var obj map[string]any
	if err = json.Unmarshal(raw, &obj); err != nil {
		return false, err
	}
	data, _ := obj["data"].(map[string]any)
	stable, _ := data["stable"].(map[string]any)
	hosts, _ := stable["server_host"].([]any)
	if obj["key"] != "http" || obj["version"] != float64(3) || obj["minor_version"] != float64(2) || data["pending"] != nil || data["yaml_migration_done"] != true || stable["server_port"] != float64(oldPort) || len(hosts) != 1 || hosts[0] != "127.0.0.1" {
		return false, fmt.Errorf("cannot safely remap pending or custom Home Assistant HTTP storage")
	}
	stable["server_port"] = newPort
	raw, err = json.Marshal(obj)
	if err != nil {
		return false, err
	}
	return true, root.WriteFile(file, raw, 0600)
}

// Copy the pinned image's bundled examples without Linux file metadata.
// Python's copytree tries to preserve attributes that Android cannot set.
func installHomeBlueprints(root *os.Root) error {
	for _, kind := range []string{"automation", "script"} {
		src := "usr/src/homeassistant/homeassistant/components/" + kind + "/blueprints"
		dst := "var/lib/home-assistant/blueprints/" + kind + "/homeassistant"
		files, err := fs.ReadDir(root.FS(), src)
		if err != nil {
			return err
		}
		if err = root.MkdirAll(dst, 0700); err != nil {
			return err
		}
		for _, file := range files {
			if !file.Type().IsRegular() || filepath.Ext(file.Name()) != ".yaml" {
				continue
			}
			raw, err := root.ReadFile(src + "/" + file.Name())
			if err != nil {
				return err
			}
			f, err := root.OpenFile(dst+"/"+file.Name(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			if _, err = f.Write(raw); err != nil {
				f.Close()
				return err
			}
			if err = f.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}
