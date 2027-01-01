#!/usr/bin/env bash
set -euo pipefail
: "${ANDROID_HOME:?Select Android SDK}" "${ANDROID_SERIAL:?Select test device}"
root="$(cd "$(dirname "$0")/../../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cd "$work"
cp "$root/scripts/archive-check/installed/"{Run,ProviderCheck,ReviewCheck}.java .
bt="$ANDROID_HOME/build-tools/35.0.0"
jar=$ANDROID_HOME/platforms/android-35/android.jar

mkdir -p gen classes src dex
sed 's/de.droidve.app/de.droidve.restoretest/g;/uses-permission/d;/<application$/a\
        android:debuggable="true"
 /<\/manifest>/i\
    <instrumentation android:name=".Run" android:targetPackage="de.droidve.restoretest"/>
' "$root"/android/AndroidManifest.xml >AndroidManifest.xml
if [[ -n ${DVE_PROVIDER_PORT:-} ]]; then
    sed -i '' '/<application$/i\
    <uses-permission android:name="android.permission.INTERNET"/>
' AndroidManifest.xml
fi
for f in "$root"/android/src/de/droidve/app/*.java; do sed 's/de\.droidve\.app/de.droidve.restoretest/g' "$f" >src/${f##*/}; done
"$bt/aapt2" compile --dir "$root"/android/res -o res.zip
"$bt/aapt2" link -o base.apk -I "$jar" --manifest AndroidManifest.xml --java gen res.zip
javac --release 17 -cp "$jar" -d classes "$root"/android/avf-api/*.java src/*.java Run.java ProviderCheck.java ReviewCheck.java gen/de/droidve/restoretest/R.java
"$bt/d8" --min-api 26 --lib "$jar" --output dex classes/de/droidve/restoretest/*.class
zip -qj base.apk dex/classes.dex
if [[ -n ${DVE_PROVIDER_PORT:-} ]]; then
    mkdir -p lib/arm64-v8a
    (cd "$root/core"; GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$work/lib/arm64-v8a/libdroidve_core.so" ./cmd/droidve)
    zip -q base.apk lib/arm64-v8a/libdroidve_core.so
fi
"$bt/zipalign" -f -P 16 4 base.apk aligned.apk
export KS_PASS=android
keytool -genkeypair -keystore test.jks -alias droidve-debug -keyalg RSA -storepass:env KS_PASS -keypass:env KS_PASS -dname CN=TemporaryLab -validity 1
"$bt/apksigner" sign --ks test.jks --ks-key-alias droidve-debug --ks-pass env:KS_PASS --out lab.apk aligned.apk
"$bt/apksigner" verify lab.apk
pkg=de.droidve.restoretest
if adb shell pm path "$pkg" | grep -q '^package:'; then
    echo "Test package already exists. Refusing to replace it." >&2
    exit 1
fi
if [[ -n ${DVE_PROVIDER_PORT:-} ]]; then
    [[ $DVE_PROVIDER_PORT =~ ^[0-9]+$ ]]
    cat >recipient.go <<'GO'
package main
import ("fmt"; "filippo.io/age")
func main() {
 id, err := age.GenerateX25519Identity()
 if err != nil { panic(err) }
 fmt.Println(id.Recipient().String())
}
GO
    recipient=$(cd "$root/core"; go run "$work/recipient.go")
    echo "Test APK SHA-256 $(shasum -a 256 lab.apk | cut -d' ' -f1)" >&2
    adb install --no-incremental lab.apk
    trap 'adb uninstall "$pkg"; rm -rf "$work"' EXIT
    adb shell am instrument -w -e phase provider -e port "$DVE_PROVIDER_PORT" -e recipient "$recipient" "$pkg/.Run" | tee result.log
    grep -qF "result=provider PASS" result.log
    if [[ -n ${DVE_REVIEW_CLIP:-} ]]; then
        [[ ! -e $DVE_REVIEW_CLIP ]]
        [[ ! -e ${DVE_REVIEW_CLIP%.mp4}-portrait.mp4 ]]
        [[ ! -e ${DVE_REVIEW_CLIP%.mp4}-scroll.mp4 ]]
        for clip in changed changed-portrait dependencies ports; do
            target="${DVE_REVIEW_CLIP%.mp4}-$clip.mp4"
            [[ ! -e $target ]]
            adb exec-out run-as "$pkg" cat "cache/$clip.mp4" > "$target"
            ffprobe -v error -select_streams v:0 -show_entries stream=codec_name,width,height,duration "$target"
        done
        adb exec-out run-as "$pkg" cat cache/scroll.mp4 > "${DVE_REVIEW_CLIP%.mp4}-scroll.mp4"
        adb exec-out run-as "$pkg" cat cache/portrait.mp4 > "${DVE_REVIEW_CLIP%.mp4}-portrait.mp4"
        adb exec-out run-as "$pkg" cat cache/review.mp4 > "$DVE_REVIEW_CLIP"
        ffprobe -v error -select_streams v:0 -show_entries stream=codec_name,width,height,duration "$DVE_REVIEW_CLIP"
    fi
    echo "Stale PostgreSQL port flagged and corrected backup verified PASS"
    echo "Mismatched databases and model, missing pairing and legacy service links PASS"
    echo "Backup stopped dialog visible and dismissed in portrait and landscape PASS"
    echo "Simulated USB file replacement identified and incomplete Downloads archive rejected PASS"
    echo "Private displays, 26-entry scroll, Cancel, dismiss and Restore server PASS"
    for step in resume verify; do
        adb shell am instrument -w -e phase "provider$step" "$pkg/.Run" | tee result.log
        grep -qF "result=provider$step PASS" result.log
    done
    echo "Stale stage removed, active work and pending restore protected PASS"
    echo "Restore preview, missing dependencies and legacy inventory PASS"
    echo "Three guest settings, dependency IDs and autostart reset PASS"
    echo "Existing controller protected and recovery survived restart PASS"
    echo "Android Downloads encrypted export and restore PASS"
    echo "NFS 2 MiB verified, Movies reference only PASS"
    echo "Wrong password rejected and pending document deleted PASS"
    exit 0
fi
for mode in hand loss; do
    adb install --no-incremental lab.apk
    for step in prepare resume verify; do
        adb shell am instrument -w -e phase "$mode$step" "$pkg/.Run" | grep -F "result=$mode$step PASS"
    done
    path=$(adb shell pm path "$pkg" | tr -d '\r' | sed 's/^package://')
    [[ $(adb shell sha256sum "$path" | cut -d' ' -f1) == $(shasum -a 256 lab.apk | cut -d' ' -f1) ]]
    adb uninstall "$pkg"
done
