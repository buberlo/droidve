"""Probe the installed development APK under its own UID without booting media."""
import argparse
import json
import subprocess
import sys

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--windows11", action="store_true", help="Initialize the ARM64 board with disposable firmware variables, disk and TPM")
args = parser.parse_args()

# The kernel build flags and visible device nodes are separate observations.
# Neither establishes acceleration. The app-UID QMP check below is decisive.
platform = r"""
if test -r /proc/config.gz; then
    zcat /proc/config.gz | grep -E '^(CONFIG_(KVM|GUNYAH)=|# CONFIG_KVM is not set)' || :
fi
for path in /sys/class/misc/kvm /dev/kvm /sys/class/misc/gunyah /dev/gunyah; do
    if test -e "$path"; then echo "$path visible"; else echo "$path not visible"; fi
done
"""
subprocess.run(["adb", "shell", "-T", platform], timeout=10, check=True)

# Keep links and QEMU state in a new private directory. No guest disks,
# installer, external networking, or fallback accelerator are attached.
probe = r"""
set -eu
profile=$2
fw="$PWD/files/qemu"
dir=$(mktemp -d "$PWD/files/tmp/kvm-check.XXXXXX")
trap 'if [ -n "${tpm:-}" ]; then kill "$tpm" 2>/dev/null || :; wait "$tpm" || :; fi; rm -rf "$dir"' EXIT
while read -r name binary; do
    case "$name$binary" in *[!A-Za-z0-9._+-]*) exit 2;; esac
    ln -s "$1/$binary" "$dir/$name"
done < files/qemu/links
cd "$dir"
export LD_LIBRARY_PATH="$dir" HOME="$dir" TMPDIR="$dir"
./qemu-system-aarch64 -accel help >&2
set -- -machine virt
if [ "$profile" = windows11 ]; then
    echo "Windows 11 ARM64 · 2 vCPUs · 4 GiB · disposable NVMe · no ISO" >&2
    cp "$fw/AAVMF_VARS.ms.fd" nvram.fd
    truncate -s 64G blank.img
    mkdir tpm
    ./swtpm socket --tpm2 --tpmstate dir=tpm --ctrl type=unixio,path=tpm.sock \
        --terminate --seccomp action=none >&2 &
    tpm=$!
    for i in $(seq 1 50); do [ ! -S tpm.sock ] || break; sleep 0.1; done
    test -S tpm.sock || exit 3
    echo "TPM 2.0 socket ready. Testing KVM only." >&2
    set -- -machine virt,gic-version=3 -smp 2 -m 4096 -device ramfb -L "$fw" \
      -drive "if=pflash,unit=0,format=raw,readonly=on,file=$fw/AAVMF_CODE.secboot.fd" \
      -drive if=pflash,unit=1,format=raw,file=nvram.fd \
      -drive file=blank.img,format=raw,if=none,id=osdisk -device nvme,drive=osdisk,serial=DVEProbe \
      -chardev socket,id=tpmchar,path=tpm.sock -tpmdev emulator,id=tpm0,chardev=tpmchar \
      -device tpm-tis-device,tpmdev=tpm0 -device qemu-xhci -device usb-tablet -device usb-kbd
fi
timeout 10 ./qemu-system-aarch64 "$@" -accel kvm -cpu host \
    -nodefaults -display none -nic none -serial none -monitor none -S -qmp stdio <<'QMP'
{"execute":"qmp_capabilities","id":"init"}
{"execute":"query-kvm","id":"kvm"}
{"execute":"quit","id":"exit"}
QMP
"""
command = ('p=$(pm path de.droidve.app | head -1 | cut -d: -f2); '
           'test -n "$p" && run-as de.droidve.app sh -s "${p%/*}/lib/arm64"')
command += " windows11" if args.windows11 else " default"
result = subprocess.run(["adb", "shell", "-T", command], input=probe,
                        text=True, stdout=subprocess.PIPE, timeout=30)
if result.returncode:
    sys.exit("KVM initialization failed. Check the device error above.")
for line in result.stdout.splitlines():
    reply = json.loads(line)
    if reply.get("id") == "kvm":
        state = reply.get("return", {})
        if state.get("present") is True and state.get("enabled") is True:
            print("QEMU initialized ARM64 KVM. No guest OS was booted.")
            break
else:
    sys.exit("The QMP reply did not confirm active KVM.")
