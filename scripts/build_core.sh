#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
WORK_ROOT="${DROIDVE_WORK_DIR:-/workspace/droidve-work}"
OUT_DIR="${DROIDVE_OUT_DIR:-${WORK_ROOT}/out}"
VERSION="${DROIDVE_VERSION:-0.1.0-mvp}"

export GOCACHE="${WORK_ROOT}/gocache"
export GOMODCACHE="${WORK_ROOT}/gomod"
export TMPDIR="${WORK_ROOT}/tmp"
export CGO_ENABLED=0

mkdir -p "${GOCACHE}" "${GOMODCACHE}" "${TMPDIR}" "${OUT_DIR}" "${OUT_DIR}/android-arm64"

LDFLAGS="-s -w -X main.version=${VERSION}"

build_target() {
  local goos="$1"
  local goarch="$2"
  local out_path="$3"
  echo "[build_core] Building ${goos}/${goarch} -> ${out_path}"
  (
    cd "${REPO_ROOT}/core"
    GOOS="${goos}" GOARCH="${goarch}" CGO_ENABLED=0 \
      go build -trimpath -ldflags "${LDFLAGS}" -o "${out_path}" ./cmd/droidve
  )
}

build_target linux   amd64 "${OUT_DIR}/droidve-linux-amd64"
build_target linux   arm64 "${OUT_DIR}/droidve-linux-arm64"
build_target darwin  arm64 "${OUT_DIR}/droidve-darwin-arm64"

# Android packaging expects executable native binaries inside jniLibs/arm64-v8a/lib*.so
# so Android extracts them into nativeLibraryDir with execute permission on modern API levels.
cp -f "${OUT_DIR}/droidve-linux-arm64" "${OUT_DIR}/android-arm64/libdroidve_core.so"
chmod 0755 "${OUT_DIR}/android-arm64/libdroidve_core.so"

(
  cd "${OUT_DIR}"
  sha256sum droidve-linux-amd64 droidve-linux-arm64 droidve-darwin-arm64 android-arm64/libdroidve_core.so > SHA256SUMS.txt
)

echo "[build_core] Done. Artifacts in ${OUT_DIR}:"
ls -lh "${OUT_DIR}/droidve-linux-amd64" "${OUT_DIR}/droidve-linux-arm64" "${OUT_DIR}/droidve-darwin-arm64" "${OUT_DIR}/android-arm64/libdroidve_core.so"
cat "${OUT_DIR}/SHA256SUMS.txt"
