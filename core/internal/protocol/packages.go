package protocol

import (
	"embed"
	"encoding/json"
	"strconv"
	"strings"
)

//go:embed packages/*
var packages embed.FS

type ServicePackage struct {
	ID, Title, Version, Category, URL, SHA256 string
	Port                                      int
	NeedsPassword                             bool
	Debian                                    []string
	Transport                                 string
	Registry                                  string
	Download                                  int64
}

var ServicePackages = func() map[string]ServicePackage {
	raw, err := packages.ReadFile("packages/index.json")
	if err != nil {
		panic(err)
	}
	var entries []ServicePackage
	if err = json.Unmarshal(raw, &entries); err != nil {
		panic(err)
	}
	out := map[string]ServicePackage{}
	for _, p := range entries {
		out[p.ID] = p
	}
	return out
}()

const ServiceStart = "/opt/droidve-launch"
const ServiceBaseSHA = "d3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2"

func (p ServicePackage) Launcher() ([]byte, error) {
	script, err := packages.ReadFile("packages/" + p.ID + ".sh")
	if err != nil {
		return nil, err
	}
	return append([]byte("#!/bin/sh\nset -eu\numask 077\nexport GODEBUG=asyncpreemptoff=1\ncd \"$HOME\"\n"), script...), nil
}

// InstallFreeMiB is the worker preflight estimate including its reserve.
// Share the computation with the catalogue so the editor can preview it.
func (p ServicePackage) InstallFreeMiB() int64 {
	need := int64(1024)
	if p.Registry != "" {
		need += p.Download * 4 >> 20
	}
	if p.ID == "photoprism" || p.ID == "code-server" {
		need += 1024
	}
	return need
}

func (p ServicePackage) Manifest() ApplianceManifest {
	a := linuxShell(p.ID, p.Title, p.Version, "controller:///api/v1/images/debian13-minimal-arm64.tar.gz", ServiceBaseSHA)
	a.Metadata.Category = p.Category
	a.Metadata.Description = "Experimental ARM64 service. Uses a verified Debian base and a pinned upstream package."
	if p.ID == "filebrowser" {
		a.Metadata.Description = "Experimental. Upstream maintenance has ended. Use isolated test data only."
	}
	a.Runtime.Fakeroot = BoolPtr(false)
	a.Runtime.Base = "debian-13"
	a.Fakeroot = a.Runtime.Fakeroot
	a.Start.Command = []string{ServiceStart}
	a.Start.WorkDir = "/var/lib/" + p.ID
	a.Start.Env["HOME"] = a.Start.WorkDir
	a.Start.Env["DVE_HTTP_PORT"] = strconv.Itoa(p.Port)
	a.Ports = []PortMapping{{Name: "http", Guest: p.Port}}
	if p.Transport == "tcp" {
		a.Ports = []PortMapping{{Name: p.ID, Guest: p.Port, Protocol: "tcp"}}
		a.Metadata.Description = "Experimental. Loopback TCP only. Installation downloads signed Debian packages. Use trusted devices only."
	}
	a.Resources.MemoryTargetMiB = 512
	if p.ID == "immich" {
		// The isolated Astra run used 860 MiB for the application alone.
		a.Resources.MemoryTargetMiB = 1024
	}
	a.Requirements.InstallFreeMiB = p.InstallFreeMiB()
	a.Requirements.DownloadBytes = p.Download
	if p.Registry != "" {
		a.Image.URL = "oci://" + p.Registry + "@sha256:" + p.SHA256
		a.Image.SHA256 = p.SHA256
		a.Runtime.Base = "oci-arm64"
		a.Metadata.Description = "Experimental native service. Downloads " + strconv.FormatInt(p.Download>>20, 10) + " MiB from " + p.Registry + ". Runs under the shared Android app identity."
	}
	if p.ID == "audiobookshelf" {
		a.Metadata.Description += " Also downloads 22 MiB of pinned Alpine Node 24 packages."
	}
	return a
}

func (p ServicePackage) Installer() ([]byte, error) {
	body, err := packages.ReadFile("packages/debian.sh")
	if err != nil {
		return nil, err
	}
	return append([]byte("#!/bin/sh\nset -eu\nset -- "+strings.Join(p.Debian, " ")+"\n"), body...), nil
}

// Gitea ships as a complete Debian appliance with its own start path.
func GiteaLauncher() ([]byte, error) { return packages.ReadFile("packages/gitea.sh") }
