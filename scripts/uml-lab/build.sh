#!/bin/bash
set -eu
cd "$(dirname "$0")/../.."
work="$PWD/.droidve-work"
lab="$work/droidx"
bt="$ANDROID_HOME/build-tools/35.0.0"
jar="$ANDROID_HOME/platforms/android-35/android.jar"
python3 scripts/prepare_droidx.py "$work" "$lab/stage"
(cd core && GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="${CC_ANDROID:-$ANDROID_HOME/ndk/29.0.14206865/toolchains/llvm/prebuilt/darwin-x86_64/bin/aarch64-linux-android29-clang}" go test -c -o "$lab/stage/lib/arm64-v8a/libdveuml_test.so" ./internal/runtime)
"$bt/aapt2" link -I "$jar" --manifest scripts/uml-lab/AndroidManifest.xml -o "$lab/base.apk" --debug-mode
javac --release 17 -classpath "$jar" -d "$lab/classes" scripts/uml-lab/Run.java
cd "$lab"
"$bt/d8" --min-api 30 --lib "$jar" --output stage classes/de/droidve/umllab/Run.class
(cd stage && zip -qr ../base.apk classes.dex lib assets)
"$bt/zipalign" -f -p 4 base.apk aligned.apk
export KS_PASS=android
"$bt/apksigner" sign --ks "$work/debug.keystore" --ks-key-alias droidve-debug --ks-pass env:KS_PASS --out lab.apk aligned.apk
"$bt/apksigner" verify lab.apk
"$bt/aapt" dump badging lab.apk | grep "^package: name='de.droidve.umllab'"
if [[ "${DROIDVE_KEEP_STAGING:-0}" != 1 ]]; then
  rm base.apk aligned.apk
fi
