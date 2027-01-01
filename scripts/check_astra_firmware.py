"""Read-only NP05J build inventory. No device writes, archive downloads or identifiers sent."""
import json
import os
import re
import subprocess
from urllib.request import urlopen


def shell(command):
    return subprocess.check_output(["adb", "shell", command], text=True, timeout=15).strip()


def main():
    if not os.environ.get("ANDROID_SERIAL"):
        raise SystemExit("Select the tablet with ANDROID_SERIAL.")
    if shell("getprop ro.product.model") != "NP05J":
        raise SystemExit("This report is specific to the NP05J.")
    print("Device: NP05J", shell("getprop ro.product.device"))
    print("Build:", shell("getprop ro.build.display.id"))
    print("Android:", shell("getprop ro.build.version.release"),
          " / Vendor Android:", shell("getprop ro.vendor.build.version.release"))
    release = shell("uname -r")
    print("Running kernel:", release)
    print(shell("zcat /proc/config.gz | grep -E '^CONFIG_(KVM|GUNYAH)='"))
    print(shell('/apex/com.android.virt/bin/vm info | grep -E "protected VMs|/dev/kvm|Available OS"'))
    match = re.search(r"-g([a-f0-9]{12,40})(?:-|$)", release)
    if match:
        with urlopen("https://android.googlesource.com/kernel/common/+/" +
                     match[1] + "?format=JSON", timeout=15) as response:
            commit = json.loads(response.read(1048576).decode().removeprefix(")]}'"))["commit"]
        if not commit.startswith(match[1]):
            raise SystemExit("Kernel revision mismatch")
        print("Google common kernel revision:", commit)
    with urlopen("https://opensource.ztedevices.com/rest/product/tabDropDown?opensourceTitle=Smart%20Phones",
                 timeout=15) as response:
        entries = json.load(response)["data"]
    packages = [item["sourceCodeTitle"] for item in entries if item.get("title") == "NP05J"]
    print("ZTE catalog:", ", ".join(packages) or "No NP05J match")
    print("Source correspondence and device installation approval require vendor confirmation.")


if __name__ == "__main__":
    main()
