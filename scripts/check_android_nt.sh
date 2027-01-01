#!/usr/bin/env bash
# Test the production ARM64 library in a disposable process, without replacing DroidVE.
set -euo pipefail
: "${ANDROID_SERIAL:?Select a test device}"
: "${ANDROID_HOME:?Set the Android SDK path}"
root=$(cd "$(dirname "$0")/.." && pwd)
apk=${1:?"Supply the path to the DroidVE APK"}
sdk="$ANDROID_HOME/platforms/android-35/android.jar"
bt="$ANDROID_HOME/build-tools/35.0.0"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if adb shell pm path de.droidve.ntcheck | grep -q '^package:'; then
    echo "Existing test package found. Leaving it unchanged." >&2
    exit 1
fi
mkdir -p "$work/stage" "$work/classes"
unzip -oq "$apk" lib/arm64-v8a/libdvent.so lib/arm64-v8a/libdvent_worker.so -d "$work/stage"
expected=12
if unzip -Z1 "$apk" | grep -Fx 'lib/arm64-v8a/libdvent_contract.so' >/dev/null; then
    unzip -oq "$apk" lib/arm64-v8a/libdvent_contract.so -d "$work/stage"
    python3 - "$work/stage/lib/arm64-v8a/libdvent_contract.so" <<'PYCODE'
import hashlib, pathlib, sys
data = pathlib.Path(sys.argv[1]).read_bytes()
# Validate the single pinned fixture, including its Windows entry point.
expected = "f75b167bce789825cb8fd8efbffae5cf026b1b77fcddfc37cc56ddbf4f0af1f1"
if sum(hashlib.sha256(data[i:i+544]).hexdigest()==expected
       for i in range(0,len(data),4096)) != 1:
    raise SystemExit("Incorrect ARM64 fixture code")
print("Verified 544 bytes of Windows ARM64 code in the packaged worker")
PYCODE
    expected=13
fi
"$bt/aapt2" link -I "$sdk" --manifest "$root/scripts/nt-check/AndroidManifest.xml" -o "$work/base.apk" --debug-mode
javac --release 17 -classpath "$sdk" -d "$work/classes" "$root/android/src/de/droidve/app/NtExecutive.java" "$root/android/src/de/droidve/app/NtProcess.java" "$root/scripts/nt-check/Run.java"
cd "$work"
"$bt/d8" --min-api 30 --lib "$sdk" --output stage classes/de/droidve/{app/NtExecutive,app/NtProcess,ntcheck/Run}.class
(cd stage && zip -qr ../base.apk classes.dex lib)
"$bt/zipalign" -f -p 4 base.apk aligned.apk
export KS_PASS=android
"$bt/apksigner" sign --ks "${DROIDVE_WORK_DIR:-$root/.droidve-work}/debug.keystore" --ks-key-alias droidve-debug --ks-pass env:KS_PASS --out lab.apk aligned.apk
adb install --no-incremental lab.apk
trap 'adb uninstall de.droidve.ntcheck; rm -rf "$work"' EXIT
adb shell am instrument -w de.droidve.ntcheck/.Run | tee result.log
grep -q '^NT_CHECK_COMPLETE' result.log
test "$(grep -c '^PASS ' result.log)" -eq "$expected"
