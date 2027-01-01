#!/usr/bin/env bash
# Builds the DroidVE rootless Android Node App (de.droidve.app) without Gradle:
# aapt2 -> javac (--release 17) -> d8 (--min-api 26) -> zipalign -> apksigner.
#
# All build intermediates, temp files, and the debug keystore stay under
# DROIDVE_WORK_DIR (defaults to <repo>/.droidve-work).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

WORK_ROOT="${DROIDVE_WORK_DIR:-${REPO_ROOT}/.droidve-work}"
OUT_DIR="${DROIDVE_OUT_DIR:-${WORK_ROOT}/out}"
if [[ -n "${DROIDVE_REHEARSAL:-}" && ( "${DROIDVE_REHEARSAL}" != 1 || -z "${DROIDVE_RELEASE:-}" ) ]]; then
  echo "Rehearsals require DROIDVE_REHEARSAL=1 and DROIDVE_RELEASE=1." >&2
  exit 1
fi
if [[ -n "${DROIDVE_RELEASE:-}" ]]; then
  RELEASE_DIR="${DROIDVE_RELEASE_DIR:-${OUT_DIR}/release}"
  if [[ "${DROIDVE_REHEARSAL:-}" == 1 ]]; then
    RELEASE_DIR="$OUT_DIR/rehearsal"
  fi
  if [[ ! ${DROIDVE_VERSION:-} =~ ^[0-9]+[.][0-9]+[.][0-9]+(-rc[.][1-9][0-9]*)?$ ||
        ! ${DROIDVE_VERSION_CODE:-} =~ ^[1-9][0-9]{0,9}$ ]] ||
        (( DROIDVE_VERSION_CODE > 2100000000 )); then
    echo "Set DROIDVE_VERSION (x.y.z or x.y.z-rc.n) and a positive Android DROIDVE_VERSION_CODE." >&2
    exit 1
  fi
  if [[ ! -f "${DROIDVE_KEYSTORE:-}" || -z "${DROIDVE_KS_ALIAS:-}" || -z "${DROIDVE_KS_PASS:-}" ||
        "${DROIDVE_KS_ALIAS:-}" == droidve-debug || "${DROIDVE_KS_PASS:-}" == android ||
        "${DROIDVE_KEYSTORE:-}" == */debug.keystore ]]; then
    echo "Release builds require an existing non-debug keystore, alias and password." >&2
    exit 1
  fi
else
  RELEASE_DIR="${OUT_DIR}/development"
fi
BUILD_DIR="${WORK_ROOT}/build/apk"
BIN_DIR="${OUT_DIR}/android-arm64"

export TMPDIR="${TMPDIR:-${WORK_ROOT}/tmp}"
mkdir -p "${TMPDIR}" "${OUT_DIR}" "${RELEASE_DIR}"

SDK="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-}}"
if [[ -z "${SDK}" ]]; then
  if [[ -d "${HOME}/Android/Sdk" ]]; then
    SDK="${HOME}/Android/Sdk"
  fi
fi
if [[ -z "${SDK}" || ! -d "${SDK}" ]]; then
  echo "[build_apk] ERROR: Android SDK not found. Set ANDROID_HOME or ANDROID_SDK_ROOT." >&2
  exit 1
fi

BT="${SDK}/build-tools/35.0.0"
PLATFORM="${SDK}/platforms/android-35"
NDK="${ANDROID_NDK_HOME:-${SDK}/ndk/29.0.14206865}"

if [[ ! -d "${BT}" ]]; then
  BT="$(ls -d "${SDK}"/build-tools/* 2>/dev/null | sort -V | tail -1 || true)"
fi
if [[ ! -d "${PLATFORM}" ]]; then
  PLATFORM="$(ls -d "${SDK}"/platforms/android-* 2>/dev/null | sort -V | tail -1 || true)"
fi
if [[ ! -d "${NDK}" ]]; then
  NDK="$(ls -d "${SDK}"/ndk/* 2>/dev/null | sort -V | tail -1 || true)"
fi

ANDROID_JAR="${PLATFORM}/android.jar"
JAVAC="${JAVA_HOME:+${JAVA_HOME}/bin/}javac"
KEYTOOL="${JAVA_HOME:+${JAVA_HOME}/bin/}keytool"

for tool in "${BT}/aapt2" "${BT}/d8" "${BT}/zipalign" "${BT}/apksigner"; do
  if [[ ! -x "${tool}" ]]; then
    echo "[build_apk] ERROR: missing Android SDK tool: ${tool}" >&2
    exit 1
  fi
done
if [[ ! -f "${ANDROID_JAR}" ]]; then
  echo "[build_apk] ERROR: missing android.jar at ${ANDROID_JAR}" >&2
  exit 1
fi

CORE_BIN="${BIN_DIR}/libdroidve_core.so"
RUNTIME_BIN="${BIN_DIR}/droidve-runtime"
EXTRACT_BIN="${BIN_DIR}/droidve-extract"

if [[ -n "${DROIDVE_RELEASE:-}" ]]; then
  # The packaged worker must report the same version as PackageManager.
  mkdir -p "$BIN_DIR"
  compiler=("$NDK"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang)
  (cd "$REPO_ROOT/core"
   GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="${compiler[0]}" go build -buildmode=pie \
     -trimpath -ldflags "-s -w -X main.version=$DROIDVE_VERSION" -o "$CORE_BIN" ./cmd/droidve)
fi

for bin in "${CORE_BIN}" "${RUNTIME_BIN}" "${EXTRACT_BIN}"; do
  if [[ ! -f "${bin}" ]]; then
    echo "[build_apk] ERROR: missing prebuilt ARM64 binary: ${bin}" >&2
    echo "[build_apk] Run ./scripts/build_core.sh and ./scripts/build_runtime.sh --android first." >&2
    exit 1
  fi
done

# Ensure debug keystore exists under WORK_ROOT (never inside git repo)
KS="${DROIDVE_KEYSTORE:-${WORK_ROOT}/debug.keystore}"
export KS_PASS="${DROIDVE_KS_PASS:-android}"
KS_ALIAS="${DROIDVE_KS_ALIAS:-droidve-debug}"
if [[ ! -f "${KS}" ]]; then
  echo "[build_apk] Generating debug keystore at ${KS}..."
  "${KEYTOOL}" -genkeypair -v \
    -keystore "${KS}" \
    -storepass:env KS_PASS \
    -keypass:env KS_PASS \
    -alias "${KS_ALIAS}" \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=DroidVE Debug, OU=DroidVE, O=DroidVE, C=DE" >/dev/null 2>&1
fi

rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/res" "${BUILD_DIR}/gen" "${BUILD_DIR}/classes" "${BUILD_DIR}/dex" "${BUILD_DIR}/apk/lib/arm64-v8a"

echo "[build_apk] Building integrated Apple and Windows modules..."
python3 "$SCRIPT_DIR/prepare_engines.py" "$WORK_ROOT" "$BUILD_DIR"
mkdir -p "$BUILD_DIR/apk/assets/licenses/DroidVE"
cp "$REPO_ROOT/LICENSE" "$REPO_ROOT/NOTICE" "$BUILD_DIR/apk/assets/licenses/DroidVE/"
python3 "$SCRIPT_DIR/collect_core_notices.py" "$CORE_BIN" "$BUILD_DIR/apk/assets/licenses/core"
python3 "$SCRIPT_DIR/prepare_droidx.py" "$WORK_ROOT" "$BUILD_DIR/apk"
APP_DIR="$BUILD_DIR/combined"
ENGINE_ARGS=(--extra-packages dev.idroid.panel:com.pocketnt.app)
ENGINE_JARS=("$BUILD_DIR"/apple/app/libs/runtime/*.jar)
mkdir -p "$BUILD_DIR/stubs"
STUBS=()
while IFS= read -r -d '' f; do STUBS+=("$f"); done < <(find "$REPO_ROOT/android/avf-api" "$BUILD_DIR/apple/app/hidden-api" -name '*.java' -print0)
"$JAVAC" --release 8 -cp "$ANDROID_JAR" -d "$BUILD_DIR/stubs" "${STUBS[@]}"
CP="$BUILD_DIR/stubs:$WORK_ROOT/engines/android.jar:$ANDROID_JAR:$BUILD_DIR/apple/app/libs/runtime/*"

echo "[build_apk] Compiling resources with aapt2..."
"${BT}/aapt2" compile --dir "${APP_DIR}/res" -o "${BUILD_DIR}/res/compiled.zip"

echo "[build_apk] Linking resources and manifest..."
manifest="$APP_DIR/AndroidManifest.xml"
link_options=(--debug-mode)
if [[ -n "${DROIDVE_RELEASE:-}" ]]; then
  link_options=(--replace-version --version-name "$DROIDVE_VERSION" --version-code "$DROIDVE_VERSION_CODE")
  if [[ "${DROIDVE_REHEARSAL:-}" == 1 ]]; then
    link_options+=(--rename-manifest-package de.droidve.rehearsal)
    sed 's/android:authorities="de\.droidve\.app\./android:authorities="de.droidve.rehearsal./g;s/android:taskAffinity="de\.droidve\.app"/android:taskAffinity="de.droidve.rehearsal"/g;s/android:scheme="droidve"/android:scheme="droidve-rehearsal"/' "$manifest" > "$BUILD_DIR/AndroidManifest.xml"
    manifest="$BUILD_DIR/AndroidManifest.xml"
  fi
fi
"${BT}/aapt2" link \
  -o "${BUILD_DIR}/base.apk" \
  -I "${ANDROID_JAR}" \
  "${ENGINE_ARGS[@]}" \
  --manifest "$manifest" \
  --min-sdk-version 26 \
  --target-sdk-version 35 \
  --java "${BUILD_DIR}/gen" \
  "${link_options[@]}" \
  "${BUILD_DIR}/res/compiled.zip"

echo "[build_apk] Building the protected ARM64 payload..."
(
  cd "$REPO_ROOT/core"
  CC_AVF=("$NDK"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang)
  GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="${CC_AVF[0]}" go build -buildmode=c-shared \
    -trimpath -ldflags '-s -w' -o "$BUILD_DIR/libdveprobe.so" ./cmd/avfprobe
  install -m 0644 "$BUILD_DIR/libdveprobe.so" "$BUILD_DIR/apk/lib/arm64-v8a/libdveprobe.so"
)

echo "[build_apk] Compiling Java 17 sources..."
JAVA_FILES=()
while IFS= read -r -d '' f; do
  JAVA_FILES+=("$f")
done < <(find "${APP_DIR}/src" "${BUILD_DIR}/gen" -name '*.java' -print0)

"${JAVAC}" --release 17 -Xlint:deprecation -classpath "$CP" -d "${BUILD_DIR}/classes" "${JAVA_FILES[@]}"

echo "[build_apk] Converting bytecode to DEX (min-api 26)..."
CLASS_FILES=()
while IFS= read -r -d '' f; do
  CLASS_FILES+=("$f")
done < <(find "${BUILD_DIR}/classes" -name '*.class' -print0)

"${BT}/d8" --release --min-api 26 --lib "${ANDROID_JAR}" --output "${BUILD_DIR}/dex" "${CLASS_FILES[@]}" "${ENGINE_JARS[@]}"

echo "[build_apk] Packaging ARM64 native binaries..."
cp -f "${CORE_BIN}"    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_core.so"
cp -f "${RUNTIME_BIN}" "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_runtime.so"
cp -f "${EXTRACT_BIN}" "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_extract.so"
if [[ -f "${WORK_ROOT}/vm/apk/assets/qemu/links" ]]; then
  python3 "$SCRIPT_DIR/collect_vm_notices.py" "$WORK_ROOT/vm" "$BUILD_DIR/apk/assets/licenses/vm"
  # Clone large firmware files on APFS. The staging tree must remain independent.
  copy_flags=(-R)
  if [[ "$(uname -s)" == Darwin ]]; then copy_flags+=(-c); fi
  cp "${copy_flags[@]}" "${WORK_ROOT}/vm/apk/." "${BUILD_DIR}/apk/"
fi
if [[ -n "${DROIDVE_SERVICE_BASE:-}" ]]; then
  base_dir="$BUILD_DIR/apk/assets/appliances"
  mkdir -p "$base_dir"
  cp "$DROIDVE_SERVICE_BASE" "$base_dir/debian13-minimal-arm64.tar.gz"
  (cd "$base_dir" && echo 'd3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2  debian13-minimal-arm64.tar.gz' | shasum -a 256 -c -)
fi
if [[ -d "${BUILD_DIR}/apk/assets" ]]; then
  (cd "${BUILD_DIR}/apk" && zip -q -X -r "${BUILD_DIR}/base.apk" assets)
fi
CXX=( "$NDK"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang++ )
"${CXX[0]}" -std=c++20 -O2 -Wall -Wextra -static-libstdc++ -fPIE -pie -Wl,-z,max-page-size=16384 -s \
  "$BUILD_DIR/windows/driver/sound/main.cpp" -laaudio -llog -o "$BUILD_DIR/apk/lib/arm64-v8a/libpntsound.so"
"${CXX[0]}" -std=c++20 -O2 -Wall -Wextra -static-libstdc++ -fPIC -shared -fvisibility=hidden -Wl,-z,max-page-size=16384 -s \
  "$REPO_ROOT/runtime/nt/executive.cpp" "$REPO_ROOT/runtime/nt/memory.cpp" "$REPO_ROOT/runtime/nt/check.cpp" "$REPO_ROOT/runtime/nt/contract/check.cpp" -o "$BUILD_DIR/apk/lib/arm64-v8a/libdvent.so"
"${CXX[0]}" -std=c++20 -O2 -Wall -Wextra -static-libstdc++ -fPIE -pie -Wl,-z,max-page-size=16384 -s \
  "$REPO_ROOT/runtime/nt/executive.cpp" "$REPO_ROOT/runtime/nt/memory.cpp" "$REPO_ROOT/runtime/nt/worker.cpp" "$REPO_ROOT/runtime/nt/scratch.cpp" "$REPO_ROOT/runtime/nt/contract/file.cpp" -o "$BUILD_DIR/apk/lib/arm64-v8a/libdvent_worker.so"
if [[ "${DROIDVE_NT_CONTRACT:-0}" == 1 ]]; then
  "$SCRIPT_DIR/link_nt_contract.sh" "$BUILD_DIR/nt-contract" "${CXX[0]}"
  cp "$BUILD_DIR/nt-contract/libdvent_contract.so" "$BUILD_DIR/apk/lib/arm64-v8a/"
fi
chmod 0755 "${BUILD_DIR}/apk/lib/arm64-v8a/"*.so

STRIP="$(ls "${NDK}"/toolchains/llvm/prebuilt/*/bin/llvm-strip 2>/dev/null | head -1 || true)"
if [[ -n "${STRIP}" && -x "${STRIP}" ]]; then
  # Strip debug info from C++ runtime/extract binaries (Go binary is already stripped via -s -w)
  "${STRIP}" --strip-debug \
    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_runtime.so" \
    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_extract.so"
fi

mv "${BUILD_DIR}/base.apk" "${BUILD_DIR}/unsigned.apk"
(cd "${BUILD_DIR}/dex" && zip -q -X "${BUILD_DIR}/unsigned.apk" classes*.dex)
(cd "${BUILD_DIR}/apk" && zip -q -X -r "${BUILD_DIR}/unsigned.apk" lib -x lib/arm64-v8a/libdveprobe.so)
(cd "${BUILD_DIR}/apk" && zip -q -X -0 "${BUILD_DIR}/unsigned.apk" lib/arm64-v8a/libdveprobe.so)

# Drop packaged staging copies before allocating the aligned archive.
if [[ "${DROIDVE_KEEP_STAGING:-0}" != 1 ]]; then
  unzip -tq "${BUILD_DIR}/unsigned.apk"
  rm -r "${BUILD_DIR}/apk"
fi
echo "[build_apk] Aligning APK..."
"${BT}/zipalign" -f -P 16 4 "${BUILD_DIR}/unsigned.apk" "${BUILD_DIR}/aligned.apk"

if [[ "${DROIDVE_KEEP_STAGING:-0}" != 1 ]]; then
  "${BT}/zipalign" -c -P 16 4 "${BUILD_DIR}/aligned.apk"
  rm "${BUILD_DIR}/unsigned.apk"
fi
FINAL_APK="${OUT_DIR}/DroidVE.apk"
if [[ "${DROIDVE_REHEARSAL:-}" == 1 ]]; then
  FINAL_APK="${OUT_DIR}/DroidVE-rehearsal.apk"
fi
RELEASE_APK="${RELEASE_DIR}/DroidVE.apk"

echo "[build_apk] Signing APK..."
"${BT}/apksigner" sign \
  --ks "${KS}" \
  --ks-key-alias "${KS_ALIAS}" \
  --ks-pass "env:KS_PASS" \
  --key-pass "env:KS_PASS" \
  --out "${FINAL_APK}" \
  "${BUILD_DIR}/aligned.apk"

python3 "$SCRIPT_DIR/check_modules.py" "$FINAL_APK" "$APP_DIR/AndroidManifest.xml"
echo "[build_apk] Verifying APK signature..."
"${BT}/apksigner" verify --verbose "${FINAL_APK}"

if [[ "${FINAL_APK}" != "${RELEASE_APK}" ]]; then
  # Keep both paths independently writable without duplicating APK data on APFS.
  if [[ "$(uname -s)" != Darwin ]] || ! cp -cf "${FINAL_APK}" "${RELEASE_APK}" 2>/dev/null; then
    cp -f "${FINAL_APK}" "${RELEASE_APK}"
  fi
  cmp -s "${FINAL_APK}" "${RELEASE_APK}" || { echo "APK copy mismatch" >&2; exit 1; }
fi
sha256sum "${FINAL_APK}" > "${FINAL_APK}.sha256"

# Retain the combined sources and compiled classes used by the device tests.
# Keep the aligned input until signature and copy checks succeed.
if [[ "${DROIDVE_KEEP_STAGING:-0}" != 1 ]]; then
  rm "${BUILD_DIR}/aligned.apk"
fi
echo "[build_apk] Built and verified:"
ls -lh "${FINAL_APK}" "${RELEASE_APK}"
