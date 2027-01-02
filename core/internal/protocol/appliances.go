package protocol

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ApplianceManifest follows the droidve/v1 Appliance format from docs/konzept.md.
type ApplianceManifest struct {
	APIVersion   string                `json:"apiVersion" yaml:"apiVersion"`
	Kind         string                `json:"kind" yaml:"kind"`
	Metadata     ApplianceMetadata     `json:"metadata" yaml:"metadata"`
	Runtime      ApplianceRuntime      `json:"runtime" yaml:"runtime"`
	Fakeroot     *bool                 `json:"fakeroot,omitempty" yaml:"fakeroot,omitempty"`
	Image        ApplianceImage        `json:"image" yaml:"image"`
	Start        ApplianceStart        `json:"start" yaml:"start"`
	Ports        []PortMapping         `json:"ports" yaml:"ports"`
	Volumes      []VolumeSpec          `json:"volumes" yaml:"volumes"`
	Healthcheck  *ApplianceHealthcheck `json:"healthcheck,omitempty" yaml:"healthcheck,omitempty"`
	Resources    ApplianceResources    `json:"resources" yaml:"resources"`
	Requirements ApplianceRequirements `json:"requirements" yaml:"requirements"`
	License      ApplianceLicense      `json:"license" yaml:"license"`
}

// ApplianceSpec is an alias for ApplianceManifest for callers expecting that name.
type ApplianceSpec = ApplianceManifest

type ApplianceMetadata struct {
	Name        string `json:"name" yaml:"name"`
	DisplayName string `json:"displayName,omitempty" yaml:"displayName,omitempty"`
	Version     string `json:"version" yaml:"version"`
	Category    string `json:"category,omitempty" yaml:"category,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

type ApplianceRuntime struct {
	Adapter  string `json:"adapter" yaml:"adapter"`
	Arch     string `json:"arch" yaml:"arch"`
	Base     string `json:"base" yaml:"base"`
	Fakeroot *bool  `json:"fakeroot,omitempty" yaml:"fakeroot,omitempty"`
}

type ApplianceImage struct {
	URL      string `json:"url" yaml:"url"`
	SHA256   string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
	Local    string `json:"local,omitempty" yaml:"local,omitempty"`
	Download string `json:"download,omitempty" yaml:"download,omitempty"`
	Size     int64  `json:"size,omitempty" yaml:"size,omitempty"`
}

// Pinned ARM64 service archives published with DroidVE v0.1.1-mvp. The signed
// image store carries the same SHA-256 values. Later releases may republish
// identical files; the controller still verifies the digest before use.
const (
	DebianMinimalARM64SHA256 = "d3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2"
	GiteaARM64SHA256         = "f11e73f4f871d16c60819c1b0fe2f56fa99e3d9d9714d7019b5d3b1ee966edd3"
	LlamaCppARM64SHA256      = "f15ede81df115bab212db4899a4d246346cd85babf6f558b718aa3054b5d067c"
	DebianMinimalARM64Size   = 32416061
	GiteaARM64Size           = 117652487
	LlamaCppARM64Size        = 150001614
	ApplianceReleaseBase     = "https://github.com/buberlo/droidve/releases/download/v0.1.1-mvp/"
)

type ApplianceStart struct {
	Command []string          `json:"command" yaml:"command"`
	Env     map[string]string `json:"env,omitempty" yaml:"env,omitempty"`
	WorkDir string            `json:"workdir,omitempty" yaml:"workdir,omitempty"`
}

type ApplianceHealthcheck struct {
	HTTP            string `json:"http,omitempty" yaml:"http,omitempty"`
	IntervalSeconds int    `json:"intervalSeconds,omitempty" yaml:"intervalSeconds,omitempty"`
}

type ApplianceResources struct {
	MemoryTargetMiB int `json:"memoryTargetMiB" yaml:"memoryTargetMiB"`
}

type ApplianceRequirements struct {
	InstallFreeMiB int64 `json:"installFreeMiB,omitempty" yaml:"installFreeMiB,omitempty"`
	DownloadBytes  int64 `json:"downloadBytes,omitempty" yaml:"downloadBytes,omitempty"`
	MinRAMMiB      int   `json:"minRamMiB" yaml:"minRamMiB"`
	Headless       bool  `json:"headless" yaml:"headless"`
}

type ApplianceLicense struct {
	Image string `json:"image" yaml:"image"`
	Notes string `json:"notes,omitempty" yaml:"notes,omitempty"`
}

// BoolPtr returns a pointer to a boolean value.
func BoolPtr(v bool) *bool {
	return &v
}

// EffectiveFakeroot returns the configured fakeroot pointer from runtime or top-level manifest.
// A nil value means default (true).
func (m ApplianceManifest) EffectiveFakeroot() *bool {
	if m.Runtime.Fakeroot != nil {
		return m.Runtime.Fakeroot
	}
	return m.Fakeroot
}

// FakerootEnabled returns true when fakeroot is nil or explicitly true.
func FakerootEnabled(f *bool) bool {
	return f == nil || *f
}

// NormalizeArch normalizes common CPU architecture names to DroidVE's canonical values (arm64 / amd64).
func NormalizeArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "aarch64", "arm64", "arm64-v8a":
		return "arm64"
	case "x86_64", "amd64", "x64":
		return "amd64"
	case "":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

// ResolveImageURL substitutes {arch} placeholders in an image URL using the normalized architecture.
func ResolveImageURL(rawURL, arch string) string {
	if rawURL == "" {
		return ""
	}
	return strings.ReplaceAll(rawURL, "{arch}", NormalizeArch(arch))
}

// BuiltinAppliances returns the default catalog shipped inside the controller binary.
func linuxShell(id, name, version, url, digest string) ApplianceManifest {
	return ApplianceManifest{APIVersion: "droidve/v1", Kind: "Appliance",
		Metadata:  ApplianceMetadata{Name: id, DisplayName: name, Version: version, Category: "Linux", Description: "Native ARM64 Linux userspace with an interactive shell. Shares the Android host kernel."},
		Runtime:   ApplianceRuntime{Adapter: "linux-pocketlinux", Arch: "arm64", Base: id},
		Image:     ApplianceImage{URL: url, SHA256: digest},
		Start:     ApplianceStart{Command: []string{"/bin/sh", "-i"}, Env: map[string]string{"TERM": "xterm-256color", "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME": "/root"}, WorkDir: "/root"},
		Resources: ApplianceResources{MemoryTargetMiB: 256}, Requirements: ApplianceRequirements{MinRAMMiB: 512, Headless: true}}
}

func BuiltinAppliances() []ApplianceManifest {
	return []ApplianceManifest{
		linuxShell("alpine", "Alpine Linux", "3.25.1", "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/aarch64/alpine-minirootfs-3.25.1-aarch64.tar.gz", "ec3045bc27d4fdb0a6f4405f7f8a71058477832225c03f853f062e949d442964"),
		linuxShell("ubuntu", "Ubuntu Base", "24.04.5", "https://cdimage.ubuntu.com/ubuntu-base/releases/24.04/release/ubuntu-base-24.04.5-base-arm64.tar.gz", "a91d5a93010193712d346d761372b7c9db6dfcf093893161c64ca107f05914f2"),
		DroidX(),
		{
			APIVersion: "droidve/v1",
			Kind:       "Appliance",
			Metadata: ApplianceMetadata{
				Name:        "gitea",
				DisplayName: "Gitea Git Server",
				Version:     "1.23.6",
				Category:    "Personal Cloud",
				Description: "Lightweight self-hosted Git service with web UI, pull requests, and CI hooks.",
			},
			Runtime: ApplianceRuntime{
				Adapter:  "linux-pocketlinux",
				Arch:     "arm64",
				Base:     "debian-13",
				Fakeroot: BoolPtr(false),
			},
			Fakeroot: BoolPtr(false),
			Image: ApplianceImage{
				URL:      "controller:///api/v1/images/gitea-debian13-{arch}.tar.gz",
				Local:    "gitea-debian13-{arch}.tar.gz",
				Download: ApplianceReleaseBase + "gitea-debian13-{arch}.tar.gz",
				SHA256:   GiteaARM64SHA256,
				Size:     GiteaARM64Size,
			},
			Start: ApplianceStart{
				Command: []string{"/opt/gitea/start-gitea.sh"},
				Env: map[string]string{
					"GITEA_HTTP_PORT": "13001",
					"GITEA_WORK_DIR":  "/var/lib/gitea",
					"HOME":            "/var/lib/gitea",
					"GODEBUG":         "asyncpreemptoff=1",
				},
				WorkDir: "/var/lib/gitea",
			},
			Ports: []PortMapping{
				{Name: "http", Guest: 13001},
			},
			Volumes: []VolumeSpec{
				{Name: "data", Path: "/var/lib/gitea"},
			},
			Healthcheck: &ApplianceHealthcheck{
				HTTP:            "http://127.0.0.1:13001/api/healthz",
				IntervalSeconds: 30,
			},
			Resources: ApplianceResources{
				MemoryTargetMiB: 768,
			},
			Requirements: ApplianceRequirements{
				MinRAMMiB: 2048,
				Headless:  true,
			},
			License: ApplianceLicense{
				Image: "MIT (Gitea) + Debian DFSG",
				Notes: "Gitea is licensed under MIT; base rootfs uses Debian 13.",
			},
		},
		{
			APIVersion: "droidve/v1",
			Kind:       "Appliance",
			Metadata: ApplianceMetadata{
				Name:        "llama-cpp",
				DisplayName: "llama.cpp Inference Server",
				Version:     "b13810",
				Category:    "Edge Inference",
				Description: "OpenAI-compatible local LLM inference server for GGUF models on CPU.",
			},
			Runtime: ApplianceRuntime{
				Adapter: "linux-pocketlinux",
				Arch:    "arm64",
				Base:    "debian-13",
			},
			Image: ApplianceImage{
				URL:      "controller:///api/v1/images/llama-cpp-debian13-{arch}.tar.gz",
				Local:    "llama-cpp-debian13-{arch}.tar.gz",
				Download: ApplianceReleaseBase + "llama-cpp-debian13-{arch}.tar.gz",
				SHA256:   LlamaCppARM64SHA256,
				Size:     LlamaCppARM64Size,
			},
			Start: ApplianceStart{
				Command: []string{"/opt/llama.cpp/start-llama.sh"},
				Env: map[string]string{
					"LLAMA_PORT": "18001",
				},
				WorkDir: "/opt/llama.cpp",
			},
			Ports: []PortMapping{
				{Name: "http", Guest: 18001},
			},
			Volumes: []VolumeSpec{
				{Name: "models", Path: "/models"},
			},
			Healthcheck: &ApplianceHealthcheck{
				HTTP:            "http://127.0.0.1:18001/health",
				IntervalSeconds: 30,
			},
			Resources: ApplianceResources{
				MemoryTargetMiB: 2048,
			},
			Requirements: ApplianceRequirements{
				MinRAMMiB: 4096,
				Headless:  true,
			},
			License: ApplianceLicense{
				Image: "MIT (llama.cpp) + Debian DFSG",
				Notes: "CPU-only inference; GGUF model weights are stored under /models.",
			},
		},
		{
			APIVersion: "droidve/v1",
			Kind:       "Appliance",
			Metadata: ApplianceMetadata{
				Name:        "debian-shell",
				DisplayName: "Debian 13 Shell",
				Version:     "13.0",
				Category:    "System",
				Description: "Minimal headless Debian 13 userspace Linux guest with interactive PTY shell.",
			},
			Runtime: ApplianceRuntime{
				Adapter: "linux-pocketlinux",
				Arch:    "arm64",
				Base:    "debian-13",
			},
			Image: ApplianceImage{
				URL:      "controller:///api/v1/images/debian13-minimal-{arch}.tar.gz",
				Local:    "debian13-minimal-{arch}.tar.gz",
				Download: ApplianceReleaseBase + "debian13-minimal-{arch}.tar.gz",
				SHA256:   DebianMinimalARM64SHA256,
				Size:     DebianMinimalARM64Size,
			},
			Start: ApplianceStart{
				Command: []string{"/bin/bash", "-l"},
				Env: map[string]string{
					"TERM": "xterm-256color",
					"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
					"HOME": "/root",
				},
				WorkDir: "/root",
			},
			Ports: []PortMapping{},
			Volumes: []VolumeSpec{
				{Name: "home", Path: "/root"},
			},
			Resources: ApplianceResources{
				MemoryTargetMiB: 256,
			},
			Requirements: ApplianceRequirements{
				MinRAMMiB: 1024,
				Headless:  true,
			},
			License: ApplianceLicense{
				Image: "Debian DFSG",
				Notes: "Minimal headless Debian 13 root filesystem.",
			},
		},
	}
}

// LoadAppliances merges built-in appliances with any YAML manifests found in dirs.
func LoadAppliances(dirs ...string) []ApplianceManifest {
	byName := make(map[string]ApplianceManifest)
	for id, p := range ServicePackages {
		byName[id] = p.Manifest()
	}
	for _, a := range BuiltinAppliances() {
		byName[a.Metadata.Name] = a
	}

	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			lower := strings.ToLower(e.Name())
			if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			var m ApplianceManifest
			if err := yaml.Unmarshal(raw, &m); err != nil {
				continue
			}
			if m.Metadata.Name != "" {
				if m.Fakeroot == nil && m.Runtime.Fakeroot != nil {
					m.Fakeroot = m.Runtime.Fakeroot
				}
				if m.Runtime.Fakeroot == nil && m.Fakeroot != nil {
					m.Runtime.Fakeroot = m.Fakeroot
				}
				byName[m.Metadata.Name] = m
			}
		}
	}

	out := make([]ApplianceManifest, 0, len(byName))
	for _, a := range byName {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Metadata.Name < out[j].Metadata.Name
	})
	return out
}
