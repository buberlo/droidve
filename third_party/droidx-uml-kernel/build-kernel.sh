#!/bin/bash
# Builds the guest kernel, User-Mode Linux, against Android's libc. Usage: build-kernel.sh arm64|x86_64
# Works in tmpfs ($LDROID_TMP) as the project's disk compresses heavily; results go to build/ARCH.
set -euo pipefail
ARCH_=${1:?arm64 or x86_64}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
SRC=${LDROID_LINUX:-/dev/shm/ldroid/linux}
O=${LDROID_TMP:-/dev/shm/ldroid}/kernel-$ARCH_
NDK=${NDK:-$HOME/droidbox-work/sdk/ndk/28.2.13676358}
TOOL=$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin
case $ARCH_ in arm64) T=aarch64 SUB=arm64;; x86_64) T=x86_64 SUB=x86;; *) exit 2;; esac
mkdir -p "$O/.shim" "$ROOT/build/$ARCH_"
printf '#!/bin/sh\nexec %s/clang "$@" --target=%s-linux-android30\n' "$TOOL" $T > "$O/.shim/clang"
cp "$O/.shim/clang" "$O/.shim/clang++"; chmod +x "$O"/.shim/clang*
for t in ld.lld llvm-ar llvm-nm llvm-objcopy llvm-objdump llvm-readelf llvm-strip; do ln -sf "$TOOL/$t" "$O/.shim/$t"; done
export PATH=$O/.shim:$TOOL:$PATH
m() { make -C "$SRC" O="$O" ARCH=um SUBARCH=$SUB LLVM=1 HOSTCC=gcc HOSTCXX=g++ -j"${JOBS:-16}" "$@"; }
[ -f "$O/.config" ] || m defconfig >/dev/null
"$SRC/scripts/kconfig/merge_config.sh" -m -O "$O" "$O/.config" "$ROOT/kernel/ldroid.config" $( [ -f "$ROOT/kernel/$ARCH_.config" ] && echo "$ROOT/kernel/$ARCH_.config") >/dev/null
m olddefconfig >/dev/null
grep -E '^CONFIG_' "$ROOT/kernel/ldroid.config" | while IFS= read -r l; do grep -qxF "$l" "$O/.config" || echo "not taken: $l"; done
# The link renames the kernel's names that libc has too, in the objects themselves. Objects that
# export such a name must be compiled again, or modpost finds the export and the name different.
if [ -f "$O/vmlinux.o" ]; then
    find "$O" -name '*.o' ! -name 'vmlinux*' ! -name '.tmp*' -print0 | xargs -0 "$TOOL/llvm-nm" -A 2>/dev/null |
        awk '{f=$1; sub(/:.*/,"",f)} $NF ~ /^__export_symbol_/ {e[f" "substr($NF,17)]=1} $NF ~ /^kernel_/ {k[f" "substr($NF,8)]=f}
             END {for (i in k) if (i in e) print k[i]}' | sort -u | xargs -r rm -fv
fi
m linux
# The stub's code runs where the kernel's data is not: the compiler must not have put a constant there
if "$TOOL/llvm-objdump" -d --section=.syscall_stub "$O/vmlinux" | grep -vE '\s(j[a-z]+|call[a-z]*)\s+0x' | grep -E '\sadrp\s|0x[0-9a-f]+\(%rip\)|[[:space:],]\*?0x6[0-9a-f]{7}([,(]|$)'; then echo "the stub refers to the kernel's data" >&2; exit 1; fi
"$TOOL/llvm-strip" -o "$ROOT/build/$ARCH_/linux" "$O/linux"
find "$O/arch/um" -name stub_exe -exec cp {} "$ROOT/build/$ARCH_/stub_exe" \;
ls -la "$ROOT/build/$ARCH_"
