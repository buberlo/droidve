#!/usr/bin/env bash
# Build or collect ARM64 appliance archives, verify them against the signed
# image store, and write SHA256SUMS. This script never uploads a release.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK_ROOT="${DROIDVE_WORK_DIR:-${REPO_ROOT}/.droidve-work}"
APPLIANCE_OUT="${DROIDVE_APPLIANCE_OUT:-${WORK_ROOT}/appliances}"
IMAGES_JSON="${REPO_ROOT}/core/internal/controller/images.json"
TAG="${DROIDVE_RELEASE_TAG:-v0.1.1-mvp}"
BUILD=0

usage() {
  cat <<'EOF'
Usage: scripts/publish_appliances.sh [--build] [--dir DIR] [--tag TAG]

Verify debian13-minimal-arm64.tar.gz, gitea-debian13-arm64.tar.gz and
llama-cpp-debian13-arm64.tar.gz against core/internal/controller/images.json.
Write SHA256SUMS-appliances.txt next to the archives and print the GitHub
Release upload commands. Pass --build to run scripts/build_appliances.sh first.

The owner uploads the verified files. This script does not publish them.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --build) BUILD=1; shift ;;
    --dir) APPLIANCE_OUT="$2"; shift 2 ;;
    --tag) TAG="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [[ "$BUILD" -eq 1 ]]; then
  "$REPO_ROOT/scripts/build_appliances.sh" --arch arm64 --target all --out-dir "$APPLIANCE_OUT"
fi

python3 - "$IMAGES_JSON" "$APPLIANCE_OUT" "$TAG" <<'PY'
import hashlib, json, sys
from pathlib import Path

images_json, out_dir, tag = sys.argv[1:]
out = Path(out_dir)
wanted = [
    "debian13-minimal-arm64.tar.gz",
    "gitea-debian13-arm64.tar.gz",
    "llama-cpp-debian13-arm64.tar.gz",
]
catalog = {item["name"]: item for item in json.loads(Path(images_json).read_text()) if item.get("kind") == "Service"}
missing = [name for name in wanted if name not in catalog]
if missing:
    sys.exit("signed image store is missing: " + ", ".join(missing))

lines = []
for name in wanted:
    path = out / name
    if not path.is_file():
        sys.exit(f"missing archive: {path}")
    digest = hashlib.sha256()
    size = 0
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(chunk)
            size += len(chunk)
    sha = digest.hexdigest()
    entry = catalog[name]
    if size != entry["size"] or sha != entry["sha256"]:
        sys.exit(f"{name} does not match the signed image store: size {size} sha256 {sha}")
    lines.append(f"{sha}  {name}")
    print(f"verified {name} ({size} bytes)")

sums = out / "SHA256SUMS-appliances.txt"
sums.write_text("\n".join(lines) + "\n")
print(f"wrote {sums}")
print()
print("Upload these files to the GitHub Release after an independent checksum review:")
for name in wanted + ["SHA256SUMS-appliances.txt"]:
    print(f"  gh release upload {tag} {out / name} --clobber")
print()
print("Pinned download URLs currently used by the controller:")
for name in wanted:
    print(f"  https://github.com/buberlo/droidve/releases/download/{tag}/{name}")
PY
