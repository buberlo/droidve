#!/usr/bin/env bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=/workspace/droidve-work
if [[ ! -w $work && ! -w $work/build ]]; then
    work=$repo/.runtime-work
    echo "Build root is read-only, using $work" >&2
fi
build_runtime() {
    local build=$work/build/runtime-$1 out=$work/out/$2
    shift 2
    mkdir -p "$build" "$out"
    export TMPDIR="$build"
    cmake -S "$repo/runtime" -B "$build" -G Ninja -DCMAKE_BUILD_TYPE=Release "$@"
    cmake --build "$build" --parallel
    install -m755 "$build/droidve-runtime" "$build/droidve-extract" "$out/"
}
case "${1:---all}" in
    --host|--android|--all) ;;
    *) echo "Usage: $0 [--host|--android|--all]" >&2; exit 2 ;;
esac
if [[ ${1:-} != --android ]]; then
    build_runtime host host
fi
if [[ ${1:-} != --host ]]; then
    export ANDROID_NDK_HOME=/opt/blur-android-work/sdk/ndk/29.0.14206865
    build_runtime android android-arm64 \
        -DCMAKE_TOOLCHAIN_FILE="$ANDROID_NDK_HOME/build/cmake/android.toolchain.cmake" \
        -DANDROID_PLATFORM=android-29 -DANDROID_ABI=arm64-v8a
fi
