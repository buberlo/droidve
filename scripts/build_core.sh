#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
WORK_ROOT="${DROIDVE_WORK_DIR:-${REPO_ROOT}/.droidve-work}"
OUT_DIR="${DROIDVE_OUT_DIR:-${WORK_ROOT}/out}"
VERSION="${DROIDVE_VERSION:-0.9.11-dev}"

export GOCACHE="${GOCACHE:-${WORK_ROOT}/gocache}"
export GOMODCACHE="${GOMODCACHE:-${WORK_ROOT}/gomod}"
export TMPDIR="${TMPDIR:-${WORK_ROOT}/tmp}"

mkdir -p "${GOCACHE}" "${GOMODCACHE}" "${TMPDIR}" "${OUT_DIR}" "${OUT_DIR}/android-arm64"

LDFLAGS="-s -w -X main.version=${VERSION}"

build_static_target() {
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

resolve_android_ndk() {
  if [[ -n "${ANDROID_NDK_HOME:-}" && -d "${ANDROID_NDK_HOME}" ]]; then
    echo "${ANDROID_NDK_HOME}"
    return 0
  fi
  local sdk_candidates=()
  [[ -n "${ANDROID_SDK_ROOT:-}" ]] && sdk_candidates+=("${ANDROID_SDK_ROOT}")
  [[ -n "${ANDROID_HOME:-}" ]] && sdk_candidates+=("${ANDROID_HOME}")
  [[ -d "${HOME}/Android/Sdk" ]] && sdk_candidates+=("${HOME}/Android/Sdk")

  for sdk in "${sdk_candidates[@]}"; do
    if [[ -d "${sdk}/ndk/29.0.14206865" ]]; then
      echo "${sdk}/ndk/29.0.14206865"
      return 0
    fi
    local latest
    latest="$(ls -d "${sdk}"/ndk/* 2>/dev/null | sort -V | tail -1 || true)"
    if [[ -n "${latest}" && -d "${latest}" ]]; then
      echo "${latest}"
      return 0
    fi
  done
  return 1
}

build_android_arm64() {
  local out_path="${OUT_DIR}/android-arm64/libdroidve_core.so"
  local ndk
  if ! ndk="$(resolve_android_ndk)"; then
    echo "[build_core] ERROR: Android NDK not found. Set ANDROID_NDK_HOME or ANDROID_HOME." >&2
    exit 1
  fi

  local host_tag="linux-x86_64"
  if [[ "$(uname -s)" == "Darwin" ]]; then
    host_tag="darwin-x86_64"
  fi
  local ndk_cc="${ndk}/toolchains/llvm/prebuilt/${host_tag}/bin/aarch64-linux-android29-clang"
  if [[ ! -x "${ndk_cc}" ]]; then
    ndk_cc="$(ls "${ndk}"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang 2>/dev/null | head -1 || true)"
  fi
  if [[ -z "${ndk_cc}" || ! -x "${ndk_cc}" ]]; then
    echo "[build_core] ERROR: aarch64-linux-android29-clang not found under NDK ${ndk}" >&2
    exit 1
  fi

  echo "[build_core] Building android/arm64 (CGO_ENABLED=1, -buildmode=pie, NDK=$(basename "${ndk}")) -> ${out_path}"
  (
    cd "${REPO_ROOT}/core"
    GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="${ndk_cc}" \
      go build -buildmode=pie -trimpath -ldflags "${LDFLAGS}" -o "${out_path}" ./cmd/droidve
  )
  chmod 0755 "${out_path}"

  if command -v file >/dev/null 2>&1; then
    file "${out_path}"
  fi
  if command -v readelf >/dev/null 2>&1; then
    echo "[build_core] Dynamic dependencies of ${out_path}:"
    readelf -d "${out_path}" | grep -E "NEEDED|FLAGS|SONAME|PIE" || true
  fi
}

build_static_target linux  amd64 "${OUT_DIR}/droidve-linux-amd64"
build_static_target linux  arm64 "${OUT_DIR}/droidve-linux-arm64"
build_static_target darwin arm64 "${OUT_DIR}/droidve-darwin-arm64"
build_android_arm64

(
  cd "${OUT_DIR}"
  sha256sum droidve-linux-amd64 droidve-linux-arm64 droidve-darwin-arm64 android-arm64/libdroidve_core.so > SHA256SUMS.txt
)

echo "[build_core] Done. Artifacts in ${OUT_DIR}:"
ls -lh "${OUT_DIR}/droidve-linux-amd64" "${OUT_DIR}/droidve-linux-arm64" "${OUT_DIR}/droidve-darwin-arm64" "${OUT_DIR}/android-arm64/libdroidve_core.so"
cat "${OUT_DIR}/SHA256SUMS.txt"
