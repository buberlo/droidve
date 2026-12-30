#!/usr/bin/env bash
set -euo pipefail

# DroidVE Appliance Builder
# Fetches/builds Gitea, llama.cpp server, and minimal Debian 13 rootfs archives into
# /workspace/droidve-work/appliances/ (never committing large binaries to git).

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
WORK_ROOT="${DROIDVE_WORK_DIR:-/workspace/droidve-work}"
APPLIANCE_OUT="${DROIDVE_APPLIANCE_OUT:-${WORK_ROOT}/appliances}"
CACHE_DIR="${WORK_ROOT}/tmp/appliance-cache"
TMPDIR="${WORK_ROOT}/tmp"
export TMPDIR

ARCH="${ARCH:-arm64}"
TARGET="all"
GITEA_VERSION="${GITEA_VERSION:-1.23.6}"
LLAMA_TAG="${LLAMA_TAG:-b5000}"
BASE_ROOTFS="${BASE_ROOTFS:-}"

usage() {
  cat <<EOF
Usage: $(basename "$0") [options]

Options:
  --target <all|debian-shell|gitea|llama-cpp>  Appliance to build (default: all)
  --arch <arm64|amd64>                         Target Linux architecture (default: arm64)
  --base-rootfs <path-to-rootfs.tar.gz>        Existing Debian 13 base rootfs tarball to layer onto
  --out-dir <dir>                              Output directory (default: ${APPLIANCE_OUT})
  -h, --help                                   Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --target) TARGET="$2"; shift 2 ;;
    --arch) ARCH="$2"; shift 2 ;;
    --base-rootfs) BASE_ROOTFS="$2"; shift 2 ;;
    --out-dir) APPLIANCE_OUT="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 2 ;;
  esac
done

case "${ARCH}" in
  arm64|aarch64)
    ARCH="arm64"
    GITEA_ARCH="linux-arm64"
    DEB_ARCH="arm64"
    ;;
  amd64|x86_64)
    ARCH="amd64"
    GITEA_ARCH="linux-amd64"
    DEB_ARCH="amd64"
    ;;
  *)
    echo "Unsupported architecture: ${ARCH} (use arm64 or amd64)" >&2
    exit 2
    ;;
esac

mkdir -p "${APPLIANCE_OUT}" "${CACHE_DIR}" "${TMPDIR}"

download_file() {
  local url="$1"
  local dst="$2"
  if [[ -f "${dst}" && -s "${dst}" ]]; then
    echo "[appliances] Using cached ${dst}"
    return 0
  fi
  echo "[appliances] Downloading ${url} -> ${dst}"
  curl -fL --retry 3 --connect-timeout 15 -o "${dst}.tmp" "${url}"
  mv -f "${dst}.tmp" "${dst}"
}

prepare_base_rootfs() {
  local stage="$1"
  mkdir -p "${stage}"

  if [[ -n "${BASE_ROOTFS}" && -f "${BASE_ROOTFS}" ]]; then
    echo "[appliances] Extracting provided base rootfs ${BASE_ROOTFS}"
    tar -xf "${BASE_ROOTFS}" -C "${stage}"
    return 0
  fi

  local cached_base="${APPLIANCE_OUT}/debian13-minimal-${ARCH}.tar.gz"
  if [[ -f "${cached_base}" && "${TARGET}" != "debian-shell" ]]; then
    echo "[appliances] Reusing built base rootfs ${cached_base}"
    tar -xzf "${cached_base}" -C "${stage}"
    return 0
  fi

  # Prefer mmdebstrap or debootstrap if available; otherwise construct a minimal FHS + busybox/alpine-compatible shell rootfs.
  if command -v mmdebstrap >/dev/null 2>&1; then
    echo "[appliances] Building Debian 13 (trixie) minimal rootfs via mmdebstrap (${DEB_ARCH})..."
    mmdebstrap --variant=minbase --arch="${DEB_ARCH}" --include=ca-certificates,git,curl,bash,coreutils trixie "${stage}" http://deb.debian.org/debian
    return 0
  fi

  echo "[appliances] mmdebstrap not found; creating minimal portable FHS rootfs skeleton (${ARCH})..."
  mkdir -p \
    "${stage}/bin" "${stage}/sbin" "${stage}/usr/bin" "${stage}/usr/sbin" \
    "${stage}/etc" "${stage}/lib" "${stage}/opt" "${stage}/root" \
    "${stage}/tmp" "${stage}/var/lib" "${stage}/var/log" "${stage}/proc" "${stage}/sys" "${stage}/dev"
  chmod 1777 "${stage}/tmp"

  cat > "${stage}/etc/os-release" <<'EOF'
PRETTY_NAME="Debian GNU/Linux 13 (trixie) - DroidVE Minimal"
NAME="Debian GNU/Linux"
VERSION_ID="13"
ID=debian
EOF
  printf '127.0.0.1 localhost\n' > "${stage}/etc/hosts"
  printf 'root:x:0:0:root:/root:/bin/sh\n' > "${stage}/etc/passwd"
  printf 'root:x:0:\n' > "${stage}/etc/group"

  # Try fetching a static busybox for the target arch so /bin/sh works standalone inside rootfs
  local bb_url=""
  if [[ "${ARCH}" == "arm64" ]]; then
    bb_url="https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox"
    # Note: official busybox.net static binaries are x86_64; for arm64 use Debian/Alpine or host busybox if matching.
    bb_url=""
  else
    bb_url="https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox"
  fi
  if [[ -n "${bb_url}" ]]; then
    if download_file "${bb_url}" "${CACHE_DIR}/busybox-${ARCH}"; then
      install -m 0755 "${CACHE_DIR}/busybox-${ARCH}" "${stage}/bin/busybox"
      ln -sf busybox "${stage}/bin/sh"
    fi
  elif [[ -x /bin/busybox && "$(uname -m)" == "aarch64" && "${ARCH}" == "arm64" ]]; then
    install -m 0755 /bin/busybox "${stage}/bin/busybox"
    ln -sf busybox "${stage}/bin/sh"
  fi
}

pack_appliance() {
  local stage="$1"
  local out_tar="$2"
  echo "[appliances] Packing ${out_tar}"
  tar -czf "${out_tar}.tmp" -C "${stage}" .
  mv -f "${out_tar}.tmp" "${out_tar}"
  sha256sum "${out_tar}" > "${out_tar}.sha256"
  echo "[appliances] Ready: ${out_tar} ($(du -h "${out_tar}" | awk '{print $1}'))"
  cat "${out_tar}.sha256"
}

build_debian_shell() {
  local stage
  stage="$(mktemp -d "${TMPDIR}/stage-debian.XXXXXX")"
  trap 'rm -rf "${stage}"' RETURN
  prepare_base_rootfs "${stage}"
  pack_appliance "${stage}" "${APPLIANCE_OUT}/debian13-minimal-${ARCH}.tar.gz"
}

build_gitea() {
  local stage
  stage="$(mktemp -d "${TMPDIR}/stage-gitea.XXXXXX")"
  trap 'rm -rf "${stage}"' RETURN
  prepare_base_rootfs "${stage}"

  local bin_cache="${CACHE_DIR}/gitea-${GITEA_VERSION}-${GITEA_ARCH}"
  local url="https://dl.gitea.com/gitea/${GITEA_VERSION}/gitea-${GITEA_VERSION}-${GITEA_ARCH}"
  download_file "${url}" "${bin_cache}"

  mkdir -p "${stage}/opt/gitea" "${stage}/var/lib/gitea/custom/conf"
  install -m 0755 "${bin_cache}" "${stage}/opt/gitea/gitea"

  cat > "${stage}/var/lib/gitea/custom/conf/app.ini" <<'EOF'
APP_NAME = DroidVE Gitea
RUN_MODE = prod

[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = 13001
DISABLE_SSH = true
OFFLINE_MODE = true

[database]
DB_TYPE = sqlite3
PATH = /var/lib/gitea/data/gitea.db

[security]
INSTALL_LOCK = false
EOF

  pack_appliance "${stage}" "${APPLIANCE_OUT}/gitea-debian13-${ARCH}.tar.gz"
}

build_llama_cpp() {
  local stage
  stage="$(mktemp -d "${TMPDIR}/stage-llama.XXXXXX")"
  trap 'rm -rf "${stage}"' RETURN
  prepare_base_rootfs "${stage}"

  mkdir -p "${stage}/opt/llama.cpp" "${stage}/models"

  local llama_bin="${CACHE_DIR}/llama-server-${LLAMA_TAG}-${ARCH}"
  if [[ ! -x "${llama_bin}" ]]; then
    if [[ "${ARCH}" == "amd64" ]]; then
      local rel_url="https://github.com/ggml-org/llama.cpp/releases/download/${LLAMA_TAG}/llama-${LLAMA_TAG}-bin-ubuntu-x64.zip"
      local zip_cache="${CACHE_DIR}/llama-${LLAMA_TAG}-x64.zip"
      if download_file "${rel_url}" "${zip_cache}" && command -v unzip >/dev/null 2>&1; then
        local ex_dir="${CACHE_DIR}/llama-ex-${LLAMA_TAG}"
        rm -rf "${ex_dir}" && mkdir -p "${ex_dir}"
        unzip -q -o "${zip_cache}" -d "${ex_dir}"
        local found
        found="$(find "${ex_dir}" -type f -name 'llama-server' | head -n 1 || true)"
        if [[ -n "${found}" ]]; then
          cp -f "${found}" "${llama_bin}"
          chmod 0755 "${llama_bin}"
          find "${ex_dir}" -type f -name '*.so*' -exec cp -f {} "${stage}/opt/llama.cpp/" \;
        fi
      fi
    fi

    # Fallback: build llama-server from upstream source if cmake + git + compiler are present
    if [[ ! -x "${llama_bin}" ]]; then
      if command -v git >/dev/null 2>&1 && command -v cmake >/dev/null 2>&1; then
        local src_dir="${WORK_ROOT}/upstream/llama.cpp"
        if [[ ! -d "${src_dir}/.git" ]]; then
          git clone --depth 1 --branch "${LLAMA_TAG}" https://github.com/ggml-org/llama.cpp.git "${src_dir}" || \
          git clone --depth 1 https://github.com/ggml-org/llama.cpp.git "${src_dir}"
        fi
        local bdir="${CACHE_DIR}/llama-build-${ARCH}"
        cmake -S "${src_dir}" -B "${bdir}" -DBUILD_SHARED_LIBS=OFF -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_SERVER=ON
        cmake --build "${bdir}" --target llama-server -j"$(nproc)"
        install -m 0755 "${bdir}/bin/llama-server" "${llama_bin}"
      else
        echo "[appliances] WARNING: prebuilt llama-server for ${ARCH} unavailable and cmake/git not installed; creating placeholder notice." >&2
        cat > "${stage}/opt/llama.cpp/README.txt" <<EOF
Place the compiled ${ARCH} llama-server binary at /opt/llama.cpp/llama-server
and your GGUF model at /models/model.gguf.
EOF
      fi
    fi
  fi

  if [[ -x "${llama_bin}" ]]; then
    install -m 0755 "${llama_bin}" "${stage}/opt/llama.cpp/llama-server"
  fi

  pack_appliance "${stage}" "${APPLIANCE_OUT}/llama-cpp-debian13-${ARCH}.tar.gz"
}

case "${TARGET}" in
  all)
    build_debian_shell
    build_gitea
    build_llama_cpp
    ;;
  debian-shell)
    build_debian_shell
    ;;
  gitea)
    build_gitea
    ;;
  llama-cpp)
    build_llama_cpp
    ;;
  *)
    echo "Unknown target: ${TARGET}" >&2
    usage
    exit 2
    ;;
esac

echo "[appliances] Completed target=${TARGET} arch=${ARCH}. Output in ${APPLIANCE_OUT}"
