#!/usr/bin/env bash
# Run after build_apk.sh on a connected ARM64 Android device.
set -euo pipefail
cd "$(dirname "$0")/../../.."
work="${DROIDVE_WORK_DIR:-$PWD/.droidve-work}"
out="${DROIDVE_OUT_DIR:-$work/out}"
sdk="${ANDROID_SDK_ROOT:-${ANDROID_HOME:?Set ANDROID_HOME}}"
ndk="${ANDROID_NDK_HOME:-$sdk/ndk/29.0.14206865}"
cxx=( "$ndk"/toolchains/llvm/prebuilt/*/bin/aarch64-linux-android29-clang++ )
src=scripts/windows-check/audio
tmp=$(mktemp -d)
device=$(adb shell mktemp -d /data/local/tmp/dve-audio.XXXXXXXX | tr -d '\r')
[[ "$device" =~ ^/data/local/tmp/dve-audio\.[a-zA-Z0-9]+$ ]]
trap 'rm -rf "$tmp"; adb shell "rm -rf $device"' EXIT
jar="$sdk/platforms/android-35/android.jar"
javac --release 11 -cp "$jar" -d "$tmp" android/src/de/droidve/app/WindowsPlayback.java "$src/PlaybackTest.java"
"$sdk/build-tools/35.0.0/d8" --min-api 29 --lib "$jar" --output "$tmp" "$tmp"/de/droidve/app/*.class
"${cxx[0]}" -std=c++20 -O2 -static-libstdc++ -I"$work/build/apk/windows/driver/common" "$src/mixer.cpp" -o "$tmp/fixture"
unzip -p "$out/DroidVE.apk" lib/arm64-v8a/libpntsound.so >"$tmp/mixer"
adb push "$tmp/fixture" "$tmp/classes.dex" "$tmp/mixer" "$device/" >/dev/null
adb shell "cd $device && chmod 555 mixer fixture && chmod 444 classes.dex || exit 1
CLASSPATH=$device/classes.dex timeout 7 app_process /system/bin de.droidve.app.PlaybackTest idle || exit 1
./fixture ./mixer & pid=\$!
CLASSPATH=$device/classes.dex timeout 9 app_process /system/bin de.droidve.app.PlaybackTest
result=\$?
kill \$pid 2>/dev/null || true
wait \$pid 2>/dev/null || true
exit \$result"
