//go:build !windows && !android

package protocol

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAudiobookshelfLauncherEnvironment(t *testing.T) {
	script, err := ServicePackages["audiobookshelf"].Launcher()
	if err != nil {
		t.Fatal(err)
	}
	// Run the embedded script with a stand-in node executable and a disposable app directory.
	home := t.TempDir()
	script = bytes.Replace(script, []byte("cd /app\n"), []byte("cd \"$HOME\"\n"), 1)
	probe := `#!/bin/sh
set -eu
test "$1" = dist-server/index.js
test "$REACT_CLIENT_PATH" = /app/client-react
test "$NUSQLITE3_PATH" = /usr/local/lib/nusqlite3/libnusqlite3.so
test "$CONFIG_PATH" = "$HOME/config"
test "$METADATA_PATH" = "$HOME/metadata"
test "$HOST" = 127.0.0.1
test "$PORT" = 13444
echo started
`
	if err = os.WriteFile(filepath.Join(home, "node"), []byte(probe), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-s")
	cmd.Env = []string{"PATH=" + home, "HOME=" + home, "DVE_HTTP_PORT=13444"}
	cmd.Stdin = bytes.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "started\n" {
		t.Fatalf("launcher: %q, %v", out, err)
	}
}

func TestJellyfinLauncher(t *testing.T) {
	script, err := ServicePackages["jellyfin"].Launcher()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	script = bytes.Replace(script, []byte("exec /jellyfin/jellyfin"), []byte(`test "$JELLYFIN_DetectNetworkChange" = false
test "$JELLYFIN_CONFIG_DIR" = "$HOME/config"
echo started`), 1)
	file := filepath.Join(home, "config/network.xml")
	for i := 0; i < 2; i++ {
		cmd := exec.Command("/bin/sh", "-s")
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "DVE_HTTP_PORT=13444"}
		cmd.Stdin = bytes.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "started\n" {
			t.Fatalf("launcher: %q, %v", out, err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			for _, part := range []string{"<InternalHttpPort>13444</InternalHttpPort>", "<EnableRemoteAccess>false</EnableRemoteAccess>", "<string>127.0.0.1</string>"} {
				if !bytes.Contains(data, []byte(part)) {
					t.Fatal(part)
				}
			}
			if err = os.WriteFile(file, append(data, []byte("<!-- preserved -->")...), 0600); err != nil {
				t.Fatal(err)
			}
		} else if !bytes.HasSuffix(data, []byte("<!-- preserved -->")) {
			t.Fatal("overwrote existing configuration")
		}
	}
}
