#!/usr/bin/env bash
# Requires the full integrated engine build environment and the two runtime binaries.
set -euo pipefail
export DROIDVE_DASHBOARD_ONLY=0
if [[ $# == 1 && $1 == --dashboard-only ]]; then
    : "${DROIDVE_DASHBOARD_RECORDINGS:?Provide the recording directory}" "${DROIDVE_DASHBOARD_PYTHON:?Select Playwright Python}"
    export DROIDVE_DASHBOARD_ONLY=1
elif [[ $# != 0 ]]; then
    echo "Usage: run.sh [--dashboard-only]" >&2
    exit 2
fi
: "${ANDROID_HOME:?Select Android SDK}" "${ANDROID_SERIAL:?Select Astra}" "${DROIDVE_RUNTIME_DIR:?Directory containing droidve-runtime and droidve-extract}"
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../../.." && pwd)"
export DROIDVE_OUT_DIR="$(mktemp -d)"
trap 'rm -rf "$DROIDVE_OUT_DIR"' EXIT
cd "$DROIDVE_OUT_DIR"
if [[ -n "${DROIDVE_ASTRA_IP:-}" || -n "${DROIDVE_MAC_IP:-}" ]]; then
  : "${DROIDVE_ASTRA_IP:?Set the Astra LAN IP}" "${DROIDVE_MAC_IP:?Set the Mac LAN IP}"
  export DROIDVE_WGCHECK="$DROIDVE_OUT_DIR/wgcheck"
  (cd "$root/core" && go build -o "$DROIDVE_WGCHECK" ./cmd/wgcheck)
fi
mkdir android-arm64
cp "$DROIDVE_RUNTIME_DIR"/droidve-{runtime,extract} android-arm64/
export DROIDVE_KS_ALIAS=rehearsal DROIDVE_KEYSTORE="$PWD/fixture.jks"
DROIDVE_KS_PASS="$(openssl rand -hex 18)"
export DROIDVE_KS_PASS
keytool -genkeypair -keystore "$DROIDVE_KEYSTORE" -alias rehearsal -storepass:env DROIDVE_KS_PASS -keypass:env DROIDVE_KS_PASS -keyalg RSA -validity 2 -dname CN=DisposableRehearsal
export DROIDVE_NT_CONTRACT=1 DROIDVE_REHEARSAL=1 DROIDVE_RELEASE=1
if [[ $DROIDVE_DASHBOARD_ONLY == 0 ]]; then
DROIDVE_VERSION=1.0.0-rc.1 DROIDVE_VERSION_CODE=10 "$root/scripts/build_apk.sh"
python3 "$root/scripts/test_payload.py" DroidVE-rehearsal.apk
mv DroidVE-rehearsal.apk previous.apk
fi
DROIDVE_VERSION=1.0.0-rc.2 DROIDVE_VERSION_CODE=11 "$root/scripts/build_apk.sh"
bt="$ANDROID_HOME/build-tools/35.0.0"
jar="$ANDROID_HOME/platforms/android-35/android.jar"
cp "$here/Upgrade.java" "$here/DashboardCheck.java" .
cat >AndroidManifest.xml <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="de.droidve.rehearsaltest">
<uses-sdk android:minSdkVersion="30" android:targetSdkVersion="35"/>
<application android:allowBackup="false"/>
<instrumentation android:name="de.droidve.app.Upgrade" android:targetPackage="de.droidve.rehearsal"/>
</manifest>
XML
mkdir -p classes dex
"$bt/aapt2" link -I "$jar" --manifest AndroidManifest.xml -o base.apk
javac --release 17 -cp "$jar:${DROIDVE_WORK_DIR:-$root/.droidve-work}/build/apk/classes" -d classes Upgrade.java DashboardCheck.java
"$bt/d8" --min-api 30 --lib "$jar" --output dex classes/de/droidve/app/*.class
# Disposable synthetic archive key only, in the test runner, never the app APK or adb arguments.
mkdir assets
cat >pub.go <<'GO'
package main
import ("fmt"; "os"; "filippo.io/age")
func main(){id,e:=age.GenerateX25519Identity();if e!=nil{panic(e)};if e=os.WriteFile(os.Args[1],[]byte(id.String()),0600);e!=nil{panic(e)};other,e:=age.GenerateX25519Identity();if e!=nil{panic(e)}
if e=os.WriteFile(os.Args[1]+"-wrong",[]byte(other.String()),0600);e!=nil{panic(e)}
fmt.Println(id.Recipient().String())}
GO
(cd "$root/core" && go run "$DROIDVE_OUT_DIR/pub.go" "$DROIDVE_OUT_DIR/assets/fixture-kit") >pub
zip -qj base.apk dex/classes.dex
zip -q base.apk assets/fixture-kit assets/fixture-kit-wrong
"$bt/apksigner" sign --ks "$DROIDVE_KEYSTORE" --ks-pass env:DROIDVE_KS_PASS --out test.apk base.apk
python3 "$here/preflight.py"
python3 "$here/check.py"
