#!/usr/bin/env bash
# Two cold boots each of two disposable protected Microdroid guests. No APK installation.
set -euo pipefail
: "${ANDROID_SERIAL:?Select the test tablet with ANDROID_SERIAL}"
: "${ANDROID_HOME:?Set ANDROID_HOME}"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="${DROIDVE_WORK_DIR:-$root/.droidve-work}"
bt="${ANDROID_HOME}/build-tools/${BUILD_TOOLS_VERSION:-35.0.0}"
ndk="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/29.0.14206865}"
cc=("$ndk"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang)
test -x "${cc[0]}"
test -f "$work/debug.keystore"
umask 077
stage=$(mktemp -d "$work/avf-test.XXXXXXXX")
remote=""
cleanup(){
  if [[ "$remote" =~ ^/data/local/tmp/dveprobe\.[a-zA-Z0-9]{8}$ ]]; then
    adb shell "cd $remote && for f in app.apk app.idsig instance-A.img data-A.img id-A instance-B.img data-B.img id-B; do if test -f \"\$f\"; then unlink \"\$f\"; fi; done; cd /; rmdir $remote" || echo 'Check temporary device files' >&2
  fi
  if [[ "$stage" == "$work"/avf-test.???????? ]]; then rm -r -- "$stage"; fi
}
trap cleanup EXIT
adb shell getprop ro.product.model
adb shell /apex/com.android.virt/bin/vm info
mkdir -p "$stage/lib/arm64-v8a"
cd "$root/core"
GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="${cc[0]}" go build -buildmode=c-shared -trimpath \
  -ldflags '-s -w' -o "$stage/lib/arm64-v8a/libdveprobe.so" ./cmd/avfprobe
cd "$stage"
unzip -p "${DROIDVE_OUT_DIR:-$work/out}/DroidVE.apk" AndroidManifest.xml >AndroidManifest.xml
# The payload runs under a separate UID inside the read-only APK mount.
chmod 0644 AndroidManifest.xml lib/arm64-v8a/libdveprobe.so
zip -q -0 small.apk AndroidManifest.xml lib/arm64-v8a/libdveprobe.so
"$bt/zipalign" -P 16 4 small.apk aligned.apk
export KS_PASS=android
"$bt/apksigner" sign --ks "$work/debug.keystore" --ks-pass env:KS_PASS --out probe.apk aligned.apk
"$bt/apksigner" verify probe.apk
remote=$(adb shell mktemp -d /data/local/tmp/dveprobe.XXXXXXXX)
[[ "$remote" =~ ^/data/local/tmp/dveprobe\.[a-zA-Z0-9]{8}$ ]]
adb push probe.apk "$remote/app.apk"
for i in 1 2 3 4; do
  case "$i" in 1|3) guest=A;; 2|4) guest=B;; esac
  echo "Protected guest $guest / boot $i"
  log="boot$i.log"
  if ! adb shell "cd $remote && timeout 40 /apex/com.android.virt/bin/vm run-app -p --name DroidVE-Probe-$guest --mem 256 --storage data-$guest.img --storage-size 33554432 --instance-id-file id-$guest --payload-binary-name libdveprobe.so app.apk app.idsig instance-$guest.img" >"$log" 2>&1 ||
     ! grep -Fq 'pVM firmware' "$log" ||
     ! grep -Fq 'DVE-AVF guest KVM ' "$log" ||
     ! grep -Fq 'DVE-AVF snapshot round trip PASS' "$log" ||
     ! grep -Fq 'payload finished with exit code 0' "$log" ||
     ! grep -Fq 'VM ended: Shutdown' "$log"; then
    grep -Ei "pVM firmware|DVE-AVF|hypervisor::|VM ended:|failed|payload finished|denied|fatal" "$log" | tail -22 >&2 || true
    tail -20 "$log" >&2
    exit 1
  fi
  grep -E 'pVM firmware|DVE-AVF|hypervisor::|VM ended:' "$log"
done
for i in 1 2; do
  digest=$(awk '/DVE-AVF created /{print $NF}' "boot$i.log" | tr -d '\r')
  [[ "$digest" =~ ^[0-9a-f]{64}$ ]]
  grep -Fq "DVE-AVF reopened $digest" "boot$((i+2)).log"
  if [[ "$i" == 1 ]]; then first="$digest"; else [[ "$first" != "$digest" ]]; fi
done
echo 'Protected guests A and B restored distinct snapshots in sequence.'
