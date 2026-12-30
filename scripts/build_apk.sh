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
RELEASE_DIR="${DROIDVE_RELEASE_DIR:-${OUT_DIR}/release}"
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

for bin in "${CORE_BIN}" "${RUNTIME_BIN}" "${EXTRACT_BIN}"; do
  if [[ ! -f "${bin}" ]]; then
    echo "[build_apk] ERROR: missing prebuilt ARM64 binary: ${bin}" >&2
    echo "[build_apk] Run ./scripts/build_core.sh and ./scripts/build_runtime.sh --android first." >&2
    exit 1
  fi
done

# Ensure debug keystore exists under WORK_ROOT (never inside git repo)
KS="${DROIDVE_KEYSTORE:-${WORK_ROOT}/debug.keystore}"
KS_PASS="${DROIDVE_KS_PASS:-android}"
KS_ALIAS="${DROIDVE_KS_ALIAS:-droidve-debug}"
if [[ ! -f "${KS}" ]]; then
  echo "[build_apk] Generating debug keystore at ${KS}..."
  "${KEYTOOL}" -genkeypair -v \
    -keystore "${KS}" \
    -storepass "${KS_PASS}" \
    -keypass "${KS_PASS}" \
    -alias "${KS_ALIAS}" \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=DroidVE Debug, OU=DroidVE, O=DroidVE, C=DE" >/dev/null 2>&1
fi

rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/res" "${BUILD_DIR}/gen" "${BUILD_DIR}/classes" "${BUILD_DIR}/dex" "${BUILD_DIR}/apk/lib/arm64-v8a"

APP_DIR="${REPO_ROOT}/android"

echo "[build_apk] Compiling resources with aapt2..."
"${BT}/aapt2" compile --dir "${APP_DIR}/res" -o "${BUILD_DIR}/res/compiled.zip"

echo "[build_apk] Linking resources and manifest..."
"${BT}/aapt2" link \
  -o "${BUILD_DIR}/base.apk" \
  -I "${ANDROID_JAR}" \
  --manifest "${APP_DIR}/AndroidManifest.xml" \
  --min-sdk-version 26 \
  --target-sdk-version 35 \
  --java "${BUILD_DIR}/gen" \
  $([[ -n "${DROIDVE_RELEASE:-}" ]] || echo --debug-mode) \
  "${BUILD_DIR}/res/compiled.zip"

echo "[build_apk] Compiling Java 17 sources..."
JAVA_FILES=()
while IFS= read -r -d '' f; do
  JAVA_FILES+=("$f")
done < <(find "${APP_DIR}/src" "${BUILD_DIR}/gen" -name '*.java' -print0)

"${JAVAC}" --release 17 -Xlint:deprecation -classpath "${ANDROID_JAR}" -d "${BUILD_DIR}/classes" "${JAVA_FILES[@]}"

echo "[build_apk] Converting bytecode to DEX (min-api 26)..."
CLASS_FILES=()
while IFS= read -r -d '' f; do
  CLASS_FILES+=("$f")
done < <(find "${BUILD_DIR}/classes" -name '*.class' -print0)

"${BT}/d8" --release --min-api 26 --lib "${ANDROID_JAR}" --output "${BUILD_DIR}/dex" "${CLASS_FILES[@]}"

echo "[build_apk] Packaging ARM64 native binaries..."
cp -f "${CORE_BIN}"    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_core.so"
cp -f "${RUNTIME_BIN}" "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_runtime.so"
cp -f "${EXTRACT_BIN}" "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_extract.so"
chmod 0755 "${BUILD_DIR}/apk/lib/arm64-v8a/"*.so

STRIP="$(ls "${NDK}"/toolchains/llvm/prebuilt/*/bin/llvm-strip 2>/dev/null | head -1 || true)"
if [[ -n "${STRIP}" && -x "${STRIP}" ]]; then
  # Strip debug info from C++ runtime/extract binaries (Go binary is already stripped via -s -w)
  "${STRIP}" --strip-debug \
    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_runtime.so" \
    "${BUILD_DIR}/apk/lib/arm64-v8a/libdroidve_extract.so"
fi

cp -f "${BUILD_DIR}/base.apk" "${BUILD_DIR}/unsigned.apk"
(cd "${BUILD_DIR}/dex" && zip -q -X "${BUILD_DIR}/unsigned.apk" classes.dex)
(cd "${BUILD_DIR}/apk" && zip -q -X -r "${BUILD_DIR}/unsigned.apk" lib)

echo "[build_apk] Aligning APK..."
"${BT}/zipalign" -f -p 4 "${BUILD_DIR}/unsigned.apk" "${BUILD_DIR}/aligned.apk"

FINAL_APK="${OUT_DIR}/DroidVE.apk"
RELEASE_APK="${RELEASE_DIR}/DroidVE.apk"

echo "[build_apk] Signing APK..."
"${BT}/apksigner" sign \
  --ks "${KS}" \
  --ks-key-alias "${KS_ALIAS}" \
  --ks-pass "pass:${KS_PASS}" \
  --key-pass "pass:${KS_PASS}" \
  --out "${FINAL_APK}" \
  "${BUILD_DIR}/aligned.apk"

echo "[build_apk] Verifying APK signature..."
"${BT}/apksigner" verify --verbose "${FINAL_APK}"

if [[ "${FINAL_APK}" != "${RELEASE_APK}" ]]; then
  cp -f "${FINAL_APK}" "${RELEASE_APK}"
fi
sha256sum "${FINAL_APK}" > "${FINAL_APK}.sha256"

echo "[build_apk] Built and verified:"
ls -lh "${FINAL_APK}" "${RELEASE_APK}"
