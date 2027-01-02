#!/usr/bin/env bash
# Regression: a minimum-size alternate signal stack must not crash trapped
# syscalls, and /proc/self/cmdline must report the guest argv rather than the
# runtime launcher. Ubuntu 26.04 uutils depends on both.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
work="${DROIDVE_WORK_DIR:-$repo/.droidve-work}"
if [[ ! -w $work && ! -w $work/build ]]; then work=$repo/.runtime-work; fi
runtime=$work/out/host/droidve-runtime
if [[ ! -x $runtime ]]; then
    cmake -S "$repo/runtime" -B "$work/build/runtime-host" -G Ninja -DCMAKE_BUILD_TYPE=Release \
        -DCMAKE_CXX_COMPILER="${CXX:-g++}" -DCMAKE_C_COMPILER="${CC:-gcc}"
    cmake --build "$work/build/runtime-host" --parallel
    mkdir -p "$work/out/host"
    install -m755 "$work/build/runtime-host/droidve-runtime" "$runtime"
fi
run=$(mktemp -d)
trap 'rm -rf "$run"' EXIT
mkdir -p "$run/root/proc" "$run/root/dev" "$run/root/tmp"
cc -Wall -Wextra -O2 -static "$repo/runtime/tests/altstack_cmdline.c" -o "$run/root/probe"
"$runtime" --root "$run/root" --instance-id altstack -- /probe /probe
echo "guest identity ok"
