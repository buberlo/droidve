#!/usr/bin/env bash
# Disposable, empty packages only. Never install or distribute these fixtures.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/check_release.py"
sdk="${ANDROID_SDK_ROOT:-${ANDROID_HOME:?Set ANDROID_HOME}}"
bt="$sdk/build-tools/35.0.0"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cd "$work"
export TEST_PASSWORD="$(openssl rand -hex 18)"
for signer in a b; do
  keytool -genkeypair -keystore "$signer.jks" -alias fixture -storepass:env TEST_PASSWORD \
    -keypass:env TEST_PASSWORD -keyalg RSA -validity 1 -dname "CN=Disposable Fixture $signer" >/dev/null 2>&1
done
build_fixture() {
  local version="$1" key="$2"
  cat > AndroidManifest.xml <<XML
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="de.droidve.app" android:versionCode="$version" android:versionName="0.0.$version">
  <uses-sdk android:minSdkVersion="30" android:targetSdkVersion="35"/>
  <application android:hasCode="false"/>
</manifest>
XML
  "$bt/aapt2" link -I "$sdk/platforms/android-35/android.jar" --manifest AndroidManifest.xml -o base.apk
  "$bt/apksigner" sign --ks "$key.jks" --ks-pass env:TEST_PASSWORD --out "$version$key.apk" base.apk
}
build_fixture 1 a
build_fixture 2 a
build_fixture 2 b
audit() { python3 "$script" --tools "$bt" "$@"; }
if audit 2a.apk --previous 1a.apk >result; then exit 1; fi
grep -q "Missing or empty lib/arm64-v8a/libdroidve_core.so" result
if grep "^HOLD:" result | grep -vE "Missing or empty|Prior artifact failed release checks"; then exit 1; fi
if audit 2b.apk --previous 1a.apk >result; then exit 1; fi
grep -q 'Signing certificate changed' result
if audit 1a.apk --previous 2a.apk >result; then exit 1; fi
grep -q 'Version code must increase' result
if audit 1a.apk --signer bad >result; then exit 1; fi
grep -q 'Unexpected signing certificate' result
echo 'PASS: same-signer version increase, empty package hold, changed signer, downgrade and untrusted fingerprint'
