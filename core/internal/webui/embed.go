package webui

import "embed"

// Files embeds the offline-capable Proxmox-VE-style Web UI assets.
//
//go:embed static/*
var Files embed.FS
