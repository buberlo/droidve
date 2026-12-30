#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK_ROOT="${DROIDVE_WORK_DIR:-${REPO_ROOT}/.droidve-work}"
APPLIANCE_OUT="${DROIDVE_APPLIANCE_OUT:-${WORK_ROOT}/appliances}"
export TMPDIR="${WORK_ROOT}/tmp"
CACHE_DIR="${TMPDIR}/appliance-cache"
mkdir -p "$CACHE_DIR"

exec python3 - "$APPLIANCE_OUT" "$CACHE_DIR" "$@" <<'PY'
import argparse
import fcntl
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

default_out, cache_path, *args = sys.argv[1:]
parser = argparse.ArgumentParser(prog="build_appliances.sh")
parser.add_argument("--arch", default=os.getenv("ARCH", "arm64"),
                    choices=["arm64", "amd64", "aarch64", "x86_64"])
parser.add_argument("--target", default="all", choices=["all", "debian-shell", "gitea", "llama-cpp"])
parser.add_argument("--out-dir", type=Path, default=Path(default_out))
parser.add_argument("--base-rootfs", type=Path, help="Use an existing Debian 13 base tarball")
options = parser.parse_args(args)
arch = {"aarch64": "arm64", "x86_64": "amd64"}.get(options.arch, options.arch)
cache = Path(cache_path).resolve()
out = options.out_dir.resolve()
out.mkdir(parents=True, exist_ok=True)
os.umask(0o022)

registry = "https://registry-1.docker.io/v2/library/debian"
debian = "https://deb.debian.org/debian"
curl = ["curl", "-fsSL", "--retry", "3", "--connect-timeout", "20", "--proto", "=https"]


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def fetch(url, name, checksum=None, headers=()):
    path = cache / name
    if path.is_file() and path.stat().st_size and (not checksum or sha256(path) == checksum):
        return path
    print(f"[appliances] Downloading {url}", flush=True)
    with tempfile.TemporaryDirectory(dir=cache) as tmp:
        part = Path(tmp) / name
        subprocess.run([*curl, *headers, "-o", part, url], check=True)
        if not part.stat().st_size or (checksum and sha256(part) != checksum):
            sys.exit(f"Empty download or SHA256 mismatch for {url}")
        part.replace(path)
    return path


def oci_digest(descriptor):
    digest = descriptor["digest"]
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
        sys.exit(f"Invalid OCI digest {digest}")
    return digest[7:]


def unpack(archive, root):
    subprocess.run(["tar", "--no-same-owner", "-xpf", archive, "-C", root], check=True)


def base_rootfs(root):
    if options.base_rootfs:
        unpack(options.base_rootfs, root)
    else:
        token = json.loads(subprocess.check_output([*curl,
            "https://auth.docker.io/token?service=registry.docker.io&scope=repository:library/debian:pull"]))
        auth = ["-H", "Authorization: Bearer " + token["token"]]
        accept = ["-H", "Accept: application/vnd.oci.image.index.v1+json, "
                  "application/vnd.docker.distribution.manifest.list.v2+json, "
                  "application/vnd.oci.image.manifest.v1+json, "
                  "application/vnd.docker.distribution.manifest.v2+json"]
        index = json.loads(subprocess.check_output([*curl, *auth, *accept,
                                                    registry + "/manifests/trixie-slim"]))
        for item in index["manifests"]:
            platform = item.get("platform", {})
            if platform.get("os") == "linux" and platform.get("architecture") == arch:
                break
        else:
            sys.exit(f"Debian trixie-slim has no linux/{arch} image")
        digest = oci_digest(item)
        manifest = fetch(registry + "/manifests/" + item["digest"], digest + ".json",
                         digest, auth + accept)
        layers = json.loads(manifest.read_bytes())["layers"]
        if not layers:
            sys.exit("Empty Debian OCI image")
        for layer in layers:
            digest = oci_digest(layer)
            unpack(fetch(registry + "/blobs/" + layer["digest"], digest + ".tar", digest, auth), root)

    if "VERSION_CODENAME=trixie" not in (root / "usr/lib/os-release").read_text():
        sys.exit("Expected a Debian trixie rootfs")
    check_elf(root / "usr/bin/dash")
    for directory in ("tmp", "dev", "proc", "sys", "opt"):
        (root / directory).mkdir(exist_ok=True)
    (root / "tmp").chmod(0o1777)
    etc = root / "etc"
    for name, contents in {
        "resolv.conf": "nameserver 1.1.1.1\nnameserver 8.8.8.8\n",
        "hosts": "127.0.0.1 localhost\n::1 localhost ip6-localhost\n",
    }.items():
        (etc / name).unlink(missing_ok=True)
        (etc / name).write_text(contents)
    for name, entries in {
        "passwd": ["root:x:0:0:root:/root:/bin/sh", "gitea:x:1000:1000:Gitea:/var/lib/gitea:/bin/sh"],
        "group": ["root:x:0:", "gitea:x:1000:"],
    }.items():
        path = etc / name
        existing = {line.split(":")[0] for line in path.read_text().splitlines()} if path.exists() else set()
        with path.open("a") as stream:
            for entry in entries:
                if entry.split(":")[0] not in existing:
                    print(entry, file=stream)


def check_elf(path):
    with path.open("rb") as stream:
        header = stream.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != {"arm64": 183, "amd64": 62}[arch]:
        sys.exit(f"Expected a linux/{arch} ELF executable at {path}")


def records(stream):
    fields = {}
    key = None
    for line in stream:
        if line == "\n":
            if fields:
                yield fields
                fields = {}
        elif line.startswith((" ", "\t")):
            if key in ("Depends", "Pre-Depends", "Provides"):
                fields[key] += " " + line.strip()
        else:
            key, _, value = line.partition(":")
            if key in ("Package", "Status", "Version", "Filename", "SHA256", "Depends", "Pre-Depends", "Provides"):
                fields[key] = value.strip()
    if fields:
        yield fields


def package_index(tmp):
    # Refresh the mutable index each build. Cache immutable package payloads by hash.
    index = tmp / "Packages.gz"
    subprocess.run([*curl, "-o", index, f"{debian}/dists/trixie/main/binary-{arch}/Packages.gz"], check=True)
    with gzip.open(index, "rt") as stream:
        return {p["Package"]: p for p in records(stream)}


def dependencies(packages, installed, requested):
    # Both the slim base and newly extracted packages can satisfy virtual deps.
    providers = {}
    for name, package in packages.items():
        for provide in package.get("Provides", "").split(","):
            if provide.strip():
                providers.setdefault(provide.split()[0], []).append(name)
    selected = {}

    def require(relation):
        candidates = []
        for option in relation.split("|"):
            dep = option.split()[0].split(":")[0]
            constraint = re.search(r"\((\S+)\s+([^)]*)\)", option)
            for name in [dep, *providers.get(dep, [])]:
                if name in selected:
                    return
                if name in installed:
                    if not constraint or subprocess.run(
                        ["dpkg", "--compare-versions", installed[name], *constraint.groups()]
                    ).returncode == 0:
                        return
                if name in packages:
                    candidates.append(name)
        if not candidates:
            sys.exit(f"No linux/{arch} package satisfies {relation}")
        name = candidates[0]
        package = selected[name] = packages[name]
        for field in ("Pre-Depends", "Depends"):
            for dep in package.get(field, "").split(","):
                if dep.strip():
                    require(dep)

    for name in requested:
        require(name)
    return selected


def install_packages(root, packages, requested):
    with (root / "var/lib/dpkg/status").open() as stream:
        installed = {p["Package"]: p["Version"] for p in records(stream)
                     if p["Status"] == "install ok installed"}
    for package in dependencies(packages, installed, requested).values():
        digest = package["SHA256"]
        deb = fetch(debian + "/" + package["Filename"], digest + ".deb", digest)
        subprocess.run(["dpkg-deb", "-x", deb, root], check=True)

    # dpkg-deb does not run update-ca-certificates, and foreign binaries
    # cannot be executed on the build host. Assemble the Mozilla bundle here.
    certs = sorted((root / "usr/share/ca-certificates/mozilla").glob("*.crt"))
    if not certs:
        sys.exit("Missing Debian CA certificates")
    bundle = root / "etc/ssl/certs/ca-certificates.crt"
    bundle.parent.mkdir(parents=True, exist_ok=True)
    bundle.write_bytes(b"\n".join(cert.read_bytes() for cert in certs))

def launcher(path, body):
    path.write_text("#!/bin/sh\nset -eu\n" + body)
    path.chmod(0o755)


def gitea(root):
    name = f"gitea-1.23.6-linux-{arch}"
    url = "https://dl.gitea.com/gitea/1.23.6/" + name
    checksum = fetch(url + ".sha256", name + ".sha256").read_text().split()[0]
    if not re.fullmatch("[0-9a-fA-F]{64}", checksum):
        sys.exit("Invalid Gitea SHA256 file")
    binary = fetch(url, name, checksum.lower())
    check_elf(binary)
    dest = root / "opt/gitea"
    dest.mkdir(parents=True, exist_ok=True)
    (root / "var/lib/gitea").mkdir(parents=True, exist_ok=True)
    shutil.copyfile(binary, dest / "gitea")
    (dest / "gitea").chmod(0o755)
    launcher(dest / "start-gitea.sh", r'''
uid=$(id -u)
if [ "$uid" = 0 ]; then
    echo "Gitea refuses to run as root. Use a non-root host user and --fakeroot 0." >&2
    exit 1
fi
export GITEA_WORK_DIR=/var/lib/gitea
export HOME="$GITEA_WORK_DIR"
cd "$GITEA_WORK_DIR"
mkdir -p custom/conf data log repositories

# Android app UIDs vary by installation. Gitea also looks up its user via NSS.
if ! RUN_USER=$(id -un 2>/dev/null); then
    RUN_USER=gitea
    sed -i "s/^gitea:x:[0-9]*:[0-9]*:/gitea:x:$uid:$(id -g):/" /etc/passwd
fi
export USER="$RUN_USER" LOGNAME="$RUN_USER"
config=/var/lib/gitea/custom/conf/app.ini
if [ ! -f "$config" ]; then
    old_umask=$(umask)
    umask 077
    secret=$(openssl rand -hex 32)
    token=$(openssl rand -hex 64)
    cat > "$config.tmp" <<EOF
APP_NAME = DroidVE Gitea
RUN_MODE = prod
RUN_USER = $RUN_USER
WORK_PATH = $GITEA_WORK_DIR

[security]
INSTALL_LOCK = true
SECRET_KEY = $secret
INTERNAL_TOKEN = $token

[database]
DB_TYPE = sqlite3
PATH = /var/lib/gitea/data/gitea.db

[repository]
ROOT = /var/lib/gitea/repositories

[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = ${GITEA_HTTP_PORT:-13001}
DISABLE_SSH = true
OFFLINE_MODE = true

[log]
MODE = console
LEVEL = Info
EOF
    mv "$config.tmp" "$config"
    umask "$old_umask"
fi
exec /opt/gitea/gitea web --config /var/lib/gitea/custom/conf/app.ini
''')


def llama(root, tmp):
    platform = "x64" if arch == "amd64" else "arm64"
    name = f"llama-b13810-bin-ubuntu-{platform}.tar.gz"
    archive = fetch("https://github.com/ggml-org/llama.cpp/releases/download/b13810/" + name, name)
    release = tmp / "release"
    release.mkdir()
    unpack(archive, release)
    dest = root / "opt/llama.cpp"
    dest.mkdir(parents=True, exist_ok=True)
    for path in [*release.rglob("llama-server"), *release.rglob("*.so*")]:
        target = dest / path.name
        if path.is_symlink():
            target.symlink_to(Path(os.readlink(path)).name)
        elif path.is_file():
            shutil.copy2(path, target)
    server = dest / "llama-server"
    if not server.is_file():
        sys.exit(f"Missing llama-server in {name}")
    check_elf(server)
    server.chmod(0o755)
    for lib in dest.glob("*.so*"):
        if not lib.is_file():
            sys.exit(f"Broken llama.cpp library link: {lib}")

    model = "SmolLM2-135M-Instruct-Q4_K_M.gguf"
    gguf = fetch("https://huggingface.co/bartowski/SmolLM2-135M-Instruct-GGUF/resolve/main/" + model, model)
    with gguf.open("rb") as stream:
        if stream.read(4) != b"GGUF" or gguf.stat().st_size < 80_000_000:
            gguf.unlink()
            sys.exit(f"Invalid GGUF download: {model}")
    (root / "models").mkdir(exist_ok=True)
    shutil.copyfile(gguf, root / "models/model.gguf")
    launcher(dest / "start-llama.sh", r'''
export LD_LIBRARY_PATH=/opt/llama.cpp
exec /opt/llama.cpp/llama-server --host 127.0.0.1 --port "${LLAMA_PORT:-18001}" \
    --model /models/model.gguf --ctx-size 1024 --threads "${LLAMA_THREADS:-4}"
''')


def pack(root, name):
    filename = f"{name}-{arch}.tar.gz"
    print(f"[appliances] Packing {filename}", flush=True)
    with tempfile.TemporaryDirectory(dir=out) as staging:
        archive = Path(staging) / filename
        subprocess.run(["tar", "--numeric-owner", "--owner=0", "--group=0",
                        "-czf", archive, "-C", root, "."], check=True)
        # Concurrent arm64 and amd64 builds publish into the same directory.
        with (out / ".build.lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            archive.replace(out / filename)
            sums = Path(staging) / "SHA256SUMS.txt"
            with sums.open("w") as stream:
                for path in sorted(out.glob("*.tar.gz")):
                    print(f"{sha256(path)}  {path.name}", file=stream)
            sums.replace(out / sums.name)


with tempfile.TemporaryDirectory(prefix="appliances-") as work:
    tmp = Path(work)
    base = tmp / "base"
    base.mkdir()
    base_rootfs(base)
    packages = package_index(tmp)
    targets = {
        "debian-shell": ("debian13-minimal", []),
        "gitea": ("gitea-debian13", ["git", "git-man"]),
        "llama-cpp": ("llama-cpp-debian13", ["libgomp1", "libstdc++6", "libgcc-s1"]),
    }
    for target, (name, required) in targets.items():
        if options.target not in ("all", target):
            continue
        root = tmp / target
        # cp -a preserves Debian hardlinks as well as merged-/usr symlinks.
        subprocess.run(["cp", "-a", base, root], check=True)
        install_packages(root, packages, ["ca-certificates", *required])
        if target == "gitea":
            gitea(root)
        elif target == "llama-cpp":
            llama(root, tmp)
        pack(root, name)
        shutil.rmtree(root)
print(f"[appliances] Ready in {out}")
PY
