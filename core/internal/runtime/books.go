package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/buberlo/droidve/internal/protocol"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Alpine's packaged Node 24 matches the upstream major version. The bundled
// upstream executable exits with SIGSYS even for --version on the Astra.
const booksMirror = "https://dl-cdn.alpinelinux.org/alpine/v3.24/main/aarch64/"

var booksDeps = []struct{ name, digest string }{
	{"ca-certificates-20261020-r0.apk", "6e3a34ed8b40718f9b9291319f7890638156a3d63807284a66d9672d3a8b1d3e"},
	{"ada-libs-4.0.0-r0.apk", "2abf46b79346803a9dbc5dd6de97ddaab907c662805547bff6c6adc76ebb7362"},
	{"c-ares-1.34.9-r0.apk", "1bda7f36597a3f6d616b0c8bd25cd611299bf353ec5ee2ae102e97694885c2f1"},
	{"icu-data-en-78.1-r0.apk", "3fa1dfb91a081f73c32a46f6ec054196caa37c9fd9569c433ddf6b29415dcf13"},
	{"icu-libs-78.1-r0.apk", "2393882dcf1e3f5be98696665c3468dd0d2a85cd568d50abd232729863df9738"},
	{"nghttp2-libs-1.70.0-r0.apk", "7ef451f4dcdc065aa872c2f3c78b9d9bb4348caa5bcc70dee0c9e1fcf8e4c1fd"},
	{"simdjson-4.2.4-r0.apk", "8e35f0644c8157c0d5ccdaaf001e70bb6640777b1b680e714e6a453d178829fd"},
	{"simdutf-9.0.0-r0.apk", "336f5dfe8b0f784462cbccb4b58f71c15d64388c784ebca8568c8615b6f3c6b2"},
	{"sqlite-libs-3.54.1-r2.apk", "e5c5d7400d4c44b46d49635d2abb12af82483e3823236988f7f381b6995ae0cf"},
	{"zstd-libs-1.6.0-r1.apk", "923a9b5fffbc8272ce65b67fa7f768a9e3ea55c395b36030dc11635f29645eae"},
	{"nodejs-24.24.0-r0.apk", "dc989867a4d24600338e787f528768e63e8ea0fce2fe22c7635c261b7f20f417"},
}

func (a *PocketLinuxAdapter) installBooksNode(ctx context.Context, spec protocol.InstanceSpec, dir string, root *os.Root) error {
	if a.cfg.ImageFetcher == nil {
		return fmt.Errorf("Node 24 package downloader unavailable")
	}
	const staging = "opt/books-apks"
	if err := root.Mkdir(staging, 0700); err != nil {
		return err
	}
	defer root.RemoveAll(staging)
	mi, tracked := a.getManaged(spec.ID)
	if tracked {
		defer mi.trackLayer(nil, protocol.InstallProgress{})
	}
	for i, dep := range booksDeps {
		if tracked {
			mi.trackLayer(nil, protocol.InstallProgress{Package: dep.name, Layer: i + 1, Layers: len(booksDeps)})
		}
		file, err := a.cfg.ImageFetcher(ctx, booksMirror+dep.name, dep.digest, "arm64")
		if err != nil {
			return fmt.Errorf("fetch %s: %w", dep.name, err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != dep.digest {
			return fmt.Errorf("checksum mismatch: %s", dep.name)
		}
		if err = root.WriteFile(staging+"/"+dep.name, data, 0600); err != nil {
			return err
		}
	}
	if tracked {
		mi.trackLayer(nil, protocol.InstallProgress{Package: "Alpine Node 24", Unpacking: true, Layer: len(booksDeps), Layers: len(booksDeps)})
	}
	const extract = `set -eu
cd /opt/books-apks
mkdir /opt/books-node
apk verify ./*.apk
for file in ./*.apk; do apk extract --destination /opt/books-node "$file"; done
export LD_LIBRARY_PATH=/opt/books-node/usr/lib
export ICU_DATA=/opt/books-node/usr/share/icu/78.1
/opt/books-node/usr/bin/node -e 'if (process.versions.node.split(".")[0] !== "24") process.exit(1); new Intl.DateTimeFormat("en").format()'
`
	cmd := exec.CommandContext(ctx, a.cfg.RuntimeBin, "--root", dir, "--instance-id", spec.ID, "--cwd", "/", "--fakeroot", "0", "--", "/bin/sh", "-c", extract)
	cmd.Dir = filepath.Dir(dir)
	cmd.Env = append(os.Environ(), "PATH=/usr/bin:/bin:/sbin:/usr/sbin", "HOME=/var/lib/audiobookshelf")
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install Alpine Node 24: %w: %.500s", err, out)
	}
	return nil
}
