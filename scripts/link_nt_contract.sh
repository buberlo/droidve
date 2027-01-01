#!/usr/bin/env bash
# This test deliberately rejects every binary other than our own exact build.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
nt="$root/runtime/nt"
out=${1:?Supply an absolute output directory}
cxx=${2:?Supply the Android ARM64 clang++ path}
"$root/scripts/build_nt_contract.sh" "$out"
cd "$out"
echo '0742d5b833684159bccb8f86ced9fd02936907ff5ea0021ebe5d64b0f667ce2c  nt-contract.exe' | shasum -a 256 -c -
"$cxx" -std=c++20 -O2 -Wall -Wextra -Werror -fPIE -pie -static-libstdc++ -fvisibility=hidden \
  -DDVE_LINK_CONTRACT -Wl,-z,max-page-size=16384,-T,"$nt/contract/layout.ld" \
  "$nt/executive.cpp" "$nt/memory.cpp" "$nt/contract/check.cpp" "$nt/contract/fixture.S" -o libdvent_contract.so
