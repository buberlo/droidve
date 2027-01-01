package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/buberlo/droidve/internal/serverbackup"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/buberlo/droidve/internal/agent"
	"github.com/buberlo/droidve/internal/controller"
	"github.com/buberlo/droidve/internal/discovery"
	"github.com/buberlo/droidve/internal/guestfiles"
)

var version = "0.9.11-dev"

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	sub := os.Args[1]
	args := os.Args[2:]

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var err error
	switch sub {
	case "server-backup", "server-restore":
		fs := flag.NewFlagSet(sub, flag.ExitOnError)
		dir := fs.String("home", "", "Offline Android app data directory, or new empty target path")
		archive := fs.String("archive", "", "Encrypted server backup file or - for streaming with one line of JSON settings")
		inventory := fs.Bool("inventory", false, "Return verified inventory after streaming restore")
		limit := fs.Int64("budget", 16<<30, "Maximum expanded size including headers")
		fs.Parse(args)
		var c serverbackup.Settings
		if *dir == "" || *archive == "" {
			err = fmt.Errorf("provide --home and --archive")
			break
		}
		if *archive == "-" {
			// Preserve any archive bytes prefetched together with the settings line.
			reader := bufio.NewReaderSize(os.Stdin, 65537)
			line, readErr := reader.ReadSlice('\n')
			if readErr != nil || json.Unmarshal(line, &c) != nil {
				err = fmt.Errorf("invalid recovery settings line")
				break
			}
			if sub == "server-backup" {
				err = serverbackup.ExportTo(*dir, os.Stdout, version, c)
			} else {
				var result serverbackup.Inventory
				result, err = serverbackup.RestoreFrom(reader, *dir, c, *limit)
				if err == nil && *inventory {
					err = json.NewEncoder(os.Stdout).Encode(result)
				}
			}
			break
		}
		if json.NewDecoder(io.LimitReader(os.Stdin, 65536)).Decode(&c) != nil {
			err = fmt.Errorf("invalid recovery settings")
			break
		}
		if sub == "server-backup" {
			err = serverbackup.Export(*dir, *archive, version, c)
		} else {
			var result serverbackup.Inventory
			result, err = serverbackup.Restore(*archive, *dir, c, *limit)
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(result)
			}
		}
	case "usb-exchange":
		err = guestfiles.Exchange(".", args, os.Stdin, os.Stdout)
	case "controller":
		err = runController(ctx, args)
	case "agent":
		err = runAgent(ctx, args)
	case "version", "-v", "--version":
		fmt.Printf("droidve %s\n", version)
		return
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n\n", sub)
		usage()
		os.Exit(2)
	}

	// Android reads only this status, never diagnostic text or archive data.

	var changed serverbackup.SourceChange
	if sub == "server-backup" && errors.As(err, &changed) {
		log.Print("Removable backup source changed or unavailable")
		os.Exit(75)
	}
	if sub == "server-restore" && errors.Is(err, serverbackup.ErrIncompatibleSettings) {
		log.Print(err)
		os.Exit(74)
	}
	if sub == "server-restore" && (errors.Is(err, serverbackup.ErrRestoreBudget) || errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)) {
		log.Print("Insufficient restore space")
		os.Exit(73)
	}
	if err != nil {
		log.Fatalf("[droidve] fatal: %v", err)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `DroidVE — Rootless Virtual Environment (%s)

Usage:
  droidve controller [flags]   Run central control plane + Proxmox-style Web UI
  droidve agent [flags]        Run worker node agent (outbound WebSocket to controller)
  droidve server-backup        Encrypt a stopped server directory
  droidve server-restore       Restore into a new directory
  droidve version              Print version

Run 'droidve <subcommand> --help' for subcommand flags.
`, version)
}

func runController(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("controller", flag.ExitOnError)
	listen := fs.String("listen", ":8443", "Listen address (e.g. :8443)")
	dataDir := fs.String("data-dir", "./controller-data", "Controller state and certificate directory")
	adminPassword := fs.String("admin-password", os.Getenv("DROIDVE_ADMIN_PASSWORD"), "Admin password (env: DROIDVE_ADMIN_PASSWORD; auto-generated if unset)")
	plainHTTP := fs.Bool("http", false, "Serve plain HTTP instead of HTTPS (for local testing)")
	publicURL := fs.String("public-url", "", "Override advertised controller URL in QR codes and LAN discovery")
	discoveryPort := fs.Int("discovery-port", discovery.DefaultPort, "UDP LAN discovery port (0 to disable)")
	applianceDir := fs.String("appliance-dir", os.Getenv("DROIDVE_APPLIANCE_DIR"), "Directory with appliance YAML manifests and .tar.gz/.tar.zst rootfs images (default: <data-dir>/appliances, fallback: ./appliances)")
	proxyTLS := fs.Bool("proxy-tls", false, "Serve dedicated guest ports over HTTPS")
	proxyBind := fs.String("proxy-bind", "", "Bind dedicated HTTP guest ports to this address (e.g. 127.0.0.1)")
	proxyPortStart := fs.Int("proxy-port-start", controller.DefaultProxyPortStart, "Start of dedicated per-guest HTTP proxy port range (0 or negative to disable)")
	proxyPortEnd := fs.Int("proxy-port-end", controller.DefaultProxyPortEnd, "End of dedicated per-guest HTTP proxy port range")
	if err := fs.Parse(args); err != nil {
		return err
	}

	srv, err := controller.New(controller.Config{
		ListenAddr:     *listen,
		DataDir:        *dataDir,
		AdminPassword:  *adminPassword,
		PlainHTTP:      *plainHTTP,
		PublicURL:      *publicURL,
		DiscoveryPort:  *discoveryPort,
		ApplianceDir:   *applianceDir,
		ProxyTLS:       *proxyTLS,
		ProxyBind:      *proxyBind,
		ProxyPortStart: *proxyPortStart,
		ProxyPortEnd:   *proxyPortEnd,
		Version:        version,
	})
	if err != nil {
		return err
	}
	return srv.Run(ctx)
}

func runAgent(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	controllerURL := fs.String("controller", os.Getenv("DROIDVE_CONTROLLER"), "Controller URL (e.g. https://192.168.1.10:8443); auto-discovers via UDP if omitted")
	pairingCode := fs.String("pairing-code", os.Getenv("DROIDVE_PAIRING_CODE"), "6-digit pairing code from controller")
	pairingToken := fs.String("pairing-token", "", "Optional pairing token from QR URI")
	nodeID := fs.String("node-id", "", "Pre-registered node ID (when using --node-token)")
	nodeToken := fs.String("node-token", os.Getenv("DROIDVE_NODE_TOKEN"), "Pre-registered node auth token")
	nodeName := fs.String("node-name", "", "Display name for this node (defaults to hostname)")
	dataDir := fs.String("data-dir", "./agent-data", "Agent state and instance storage directory")
	runtimeBin := fs.String("runtime-bin", "", "Path to droidve-runtime binary (if empty, falls back to host-exec)")
	extractBin := fs.String("extract-bin", "", "Optional path to droidve-extract binary")
	applianceDir := fs.String("appliance-dir", "", "Directory containing prebuilt appliance rootfs archives")
	insecureTLS := fs.Bool("insecure-tls", false, "Skip TLS certificate verification")
	caFingerprint := fs.String("ca-fingerprint", "", "Expected Cluster CA SHA-256 fingerprint for certificate pinning")
	statusAddr := fs.String("status-addr", "127.0.0.1:48444", "Local JSON status HTTP address for Android app UI (empty to disable)")
	heartbeat := fs.Duration("heartbeat-interval", 10*time.Second, "Heartbeat interval")
	lanProxy := fs.Bool("lan-proxy", true, "Forward configured guest LAN ports via local TCP proxy")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ag, err := agent.New(agent.Config{
		ControllerURL:     *controllerURL,
		PairingCode:       *pairingCode,
		PairingToken:      *pairingToken,
		NodeID:            *nodeID,
		NodeToken:         *nodeToken,
		NodeName:          *nodeName,
		DataDir:           *dataDir,
		RuntimeBin:        *runtimeBin,
		ExtractBin:        *extractBin,
		ApplianceDir:      *applianceDir,
		InsecureTLS:       *insecureTLS,
		CAFingerprint:     *caFingerprint,
		StatusAddr:        *statusAddr,
		HeartbeatInterval: *heartbeat,
		EnableLANProxy:    *lanProxy,
	})
	if err != nil {
		return err
	}
	return ag.Run(ctx)
}
