#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
source_dir="$root/runtime/nt/contract"
target=${1:?Supply output directory}
mkdir -p "$target"
llvm=${LLVM_BIN:-/opt/homebrew/opt/llvm/bin}
"$llvm/llvm-dlltool" -m arm64 -d "$source_dir/ntdll.def" -l "$target/ntdll.lib"
"$llvm/clang" --target=aarch64-pc-windows-msvc -std=c++20 -O2 -Wall -Werror -c "$source_dir/check.cpp" -o "$target/check.obj"
lld-link /machine:arm64 /nodefaultlib /subsystem:console /entry:entry /timestamp:0 "/out:$target/nt-contract.exe" "$target/check.obj" "$target/ntdll.lib"
"$llvm/llvm-readobj" --coff-imports "$target/nt-contract.exe"
if [[ "${DROIDVE_FILE_CHECK:-0}" == 1 ]]; then
  for lib in file kernel32; do
    "$llvm/llvm-dlltool" -m arm64 -d "$source_dir/$lib.def" -l "$target/$lib.lib"
  done
  "$llvm/clang" --target=aarch64-pc-windows-msvc -std=c++20 -O2 -Wall -Werror -c "$source_dir/file.cpp" -o "$target/file.obj"
  lld-link /machine:arm64 /nodefaultlib /subsystem:console /entry:entry /timestamp:0 "/out:$target/nt-file.exe" "$target/file.obj" "$target/file.lib" "$target/kernel32.lib"
  "$llvm/llvm-readobj" --coff-imports "$target/nt-file.exe"
fi
