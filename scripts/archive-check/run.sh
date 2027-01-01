#!/usr/bin/env bash
# Runs against an isolated shell directory. No installed server access required.
set -euo pipefail
: "${ANDROID_HOME:?Set ANDROID_HOME}"
: "${ANDROID_SERIAL:?Select an Android ARM64 test device}"
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
jar="$ANDROID_HOME/platforms/android-35/android.jar"
mkdir "$work/classes"
javac --release 17 -cp "$jar" -d "$work/classes" scripts/archive-check/{Check,Resume}.java android/src/de/droidve/app/{ServerArchiveStream,RestoreTransaction}.java
"$ANDROID_HOME/build-tools/35.0.0/d8" --min-api 26 --lib "$jar" --output "$work/check.jar" "$work"/classes/de/droidve/app/*.class
cat >"$work/key.go" <<'GO'
package main
import ("fmt"; "filippo.io/age")
func main() {
 id, err := age.GenerateX25519Identity()
 if err != nil { panic(err) }
 fmt.Println(id.Recipient().String())
}
GO
cd core
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -o "$work/core" ./cmd/droidve
recipient=$(go run "$work/key.go")
remote=$(adb shell mktemp -d /data/local/tmp/dve-stream.XXXXXXXX | tr -d '\r')
[[ $remote =~ ^/data/local/tmp/dve-stream\.[a-zA-Z0-9]{8}$ ]]
trap 'adb shell rm -rf "$remote"; rm -rf "$work"' EXIT
adb push "$work/core" "$work/check.jar" "$remote/"
adb shell "chmod 444 $remote/check.jar && chmod 700 $remote/core && TMPDIR=$remote CLASSPATH=$remote/check.jar app_process /system/bin de.droidve.app.Check $remote $recipient"

for phase in start resume; do
    adb shell "TMPDIR=$remote CLASSPATH=$remote/check.jar app_process /system/bin de.droidve.app.Resume $remote $phase"
done
