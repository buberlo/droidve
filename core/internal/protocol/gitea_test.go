package protocol

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGiteaOwnerResume(t *testing.T) {
	launch, err := GiteaLauncher()
	if err != nil {
		t.Fatal(err)
	}
	_, setup, ok := strings.Cut(string(launch), "if [ -f .initial ]; then")
	if !ok {
		t.Fatal("missing bootstrap")
	}
	setup, _, ok = strings.Cut(setup, "exec /opt/gitea/gitea web")
	if !ok {
		t.Fatal("web start must follow bootstrap")
	}
	setup = "set -eu\nconfig=test\nif [ -f .initial ]; then" + strings.ReplaceAll(setup, "/opt/gitea/gitea", "./fixture")
	const header = "ID   Username     Email                 IsActive\n"
	const owner = "1 server-admin admin@droidve.invalid true\n"
	for _, tc := range []struct {
		name, listing   string
		success, create bool
	}{
		{"fresh", header, true, true},
		{"interrupted", header + owner, true, false},
		{"inactive", header + strings.Replace(owner, "true", "false", 1), false, false},
		{"wrong address", header + strings.Replace(owner, "admin@", "other@", 1), false, false},
		{"ambiguous", header + owner + "2 someone other@example.invalid true\n", false, false},
		{"unknown format", "unknown", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, value string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write(".initial", "synthetic fixture only")
			write("listing", tc.listing)
			write("fixture", `#!/bin/sh
case "$1 $2 $3" in
 "migrate "*) exit 0 ;;
 "admin user list") cat listing ;;
 "admin user create") touch created ;;
 *) exit 2 ;;
esac
`)
			cmd := exec.Command("sh", "-c", setup)
			cmd.Dir = dir
			err := cmd.Run()
			if (err == nil) != tc.success {
				t.Fatal("unexpected result", err)
			}
			_, err = os.Stat(filepath.Join(dir, "created"))
			if (err == nil) != tc.create {
				t.Fatal("unexpected account creation")
			}
			_, err = os.Stat(filepath.Join(dir, ".initial"))
			if os.IsNotExist(err) != tc.success {
				t.Fatal("unexpected credential cleanup")
			}
		})
	}
}
