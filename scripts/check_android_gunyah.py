"""Non-booting Gunyah compatibility check on an explicitly selected Android device."""
import os
import subprocess

if not os.environ.get("ANDROID_SERIAL"):
    raise SystemExit("Set ANDROID_SERIAL to the test device.")

def shell(command):
    subprocess.run(["adb", "shell", "-T", command], check=True, timeout=15)

shell("""
getprop ro.build.display.id
getenforce
ls -lZ /dev/gunyah
ps -AZ | grep ' de.droidve.app$' | cut -d' ' -f1
dumpsys package de.droidve.app | grep 'VIRTUAL_MACHINE: granted' || :
/apex/com.android.virt/bin/vm info
""")
# Only report the current APK process. A development shell has a different domain.
pid = subprocess.check_output(["adb", "shell", "pidof", "de.droidve.app"],
                              text=True, timeout=10).strip()
if not pid.isdecimal():
    raise SystemExit("Open DroidVE and select Host > Virtualization.")
log = subprocess.check_output(["adb", "shell", "logcat", "-d", "--pid=" + pid,
                               "-t", "1000", "-s", "DroidVE-AVF:I"],
                              text=True, timeout=15)
prefix = f"Direct /dev/gunyah access from app PID {pid}: "
events = [line for line in log.splitlines() if prefix in line]
if not events:
    raise SystemExit("Open Host > Virtualization in DroidVE to run the in-app check.")
capabilities = [line for line in log.splitlines() if "Custom VM permission" in line]
if capabilities:
    print(capabilities[-1])
print(events[-1], flush=True)

# run-as has a different SELinux domain from the normal app process.
# Only open and close the standard device. No VM request, mapping or data I/O.
print("Development UID check (run-as, not the live app process)", flush=True)
shell("""run-as de.droidve.app sh -c '
id -Z
ls -l /dev/gunyah || :
if (exec 3</dev/gunyah); then
    echo "Gunyah open succeeded. Guest support remains untested."
else
    echo "Gunyah open failed in this context."
fi
'""")
