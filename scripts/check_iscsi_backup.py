"""Use the loopback-only gotgt fixture (port 18855) with a new disposable LUN."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import time

from check_smb_disk import adb


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def expected_disk(path, count):
    h = hashlib.sha256()
    with path.open("rb") as f:
        h.update(f.read(4096))
        for i in range(count):
            h.update(bytes([i+1]) * (1 << 20))
        f.seek(4096 + (count << 20))
        for part in iter(lambda: f.read(1 << 20), b""):
            h.update(part)
    return h.hexdigest()


def drill(root, args):
    label = "iSCSI-" + secrets.token_hex(16)
    disk = root / (label + ".dve")
    with disk.open("xb") as f:
        f.write(f"DroidVE disk v1\n{label}\n1\n".encode())
        f.truncate(4096 + (1 << 30))
        for i in range(1024):
            f.seek(4096 + (i << 20))
            f.write(secrets.token_bytes(4096))
        f.seek(-512, 2)
        f.write(secrets.token_bytes(512))
    sha = digest(disk)
    if args.transfer:
        middle, final = (expected_disk(disk, n) for n in (50, 100))
    test = "TestISCSITransfer" if args.transfer else "TestISCSIBackup"
    disposable = "yes" if args.transfer else "no"
    config = dict(storages=[dict(deviceID=1000, path="file:"+str(disk),
                                 online=True, thinProvisioning=False, blockShift=9)],
                  iscsiportals=[dict(id=0, portal="127.0.0.1:18855")],
                  iscsitargets={"iqn.2016-09.com.gotgt.gostor:02:example-tgt-0":
                                dict(tpgts={"1":[0]}, luns={"0":1000})})
    (root/"config.json").write_text(json.dumps(config))
    with socket.socket() as sock:
        # Match the Go fixture listener when the previous session is in TIME_WAIT.
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind(("127.0.0.1",18855))
        sock.listen(1)
    server = subprocess.Popen([args.server.resolve()], cwd=root,
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        time.sleep(1)
        if server.poll() is not None:
            raise RuntimeError("Fixture startup failed")
        port = adb("reverse","tcp:0","tcp:18855")
        if not port.isdigit():
            raise RuntimeError("Invalid port")
        try:
            d = adb("shell","mktemp -d /data/local/tmp/dve-lun.XXXXXX")
            if not re.fullmatch(r"/data/local/tmp/dve-lun[.]\w{6}", d):
                raise RuntimeError("Invalid test directory")
            try:
                adb("push",args.binary,d+"/test")
                cmd = (f"cd {d} && chmod 700 test && DVE_ISCSI_PORT={port} "
                       f"DVE_ISCSI_LABEL={label} DVE_ISCSI_SHA={sha} TMPDIR={d} "
                       f"DVE_ISCSI_DISPOSABLE={disposable} ./test -test.run '^{test}$' -test.v -test.timeout 420s")
                with subprocess.Popen(["adb","shell","-T",cmd],text=True,
                                      stdin=subprocess.PIPE,stdout=subprocess.PIPE) as runner:
                    offline = resumed = False
                    for line in runner.stdout:
                        print(line.rstrip(),flush=True)
                        if "iSCSI reconnect requested" in line and args.transfer and offline:
                            if digest(disk) != middle:
                                raise RuntimeError("Unexpected partial disk contents")
                            print("iSCSI 50 MiB and untouched remainder verified on host", flush=True)
                            server = subprocess.Popen([args.server.resolve()], cwd=root,
                                                      stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                            time.sleep(1)
                            if server.poll() is not None:
                                raise RuntimeError("Fixture restart failed")
                            runner.stdin.write("online\n")
                            runner.stdin.flush()
                            resumed = True
                        if "iSCSI disconnect for restore" in line or "iSCSI disconnect at 50 MiB" in line:
                            server.terminate()
                            server.wait(timeout=8)
                            runner.stdin.write("offline\n")
                            runner.stdin.flush()
                            offline = True
                    if runner.wait() or not offline:
                        raise RuntimeError("Incomplete test")
                    if args.transfer:
                        if not resumed or digest(disk) != final:
                            raise RuntimeError("Unexpected final LUN contents")
                        print("iSCSI host verified 100 MiB, header and untouched remainder PASS")
                        return
                    if digest(disk) != sha:
                        raise RuntimeError("Incomplete test or changed source")
                    print("iSCSI original LUN unchanged PASS")
            finally:
                adb("shell",f"unlink {d}/test && rmdir {d}")
        finally:
            adb("reverse","--remove","tcp:"+port)
    finally:
        server.terminate()
        server.wait(timeout=8)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("server",type=Path)
    parser.add_argument("binary",type=Path)
    parser.add_argument("--transfer", action="store_true", help="Interrupt and resume a synthetic 100 MiB write")
    args = parser.parse_args()
    if not os.environ.get("ANDROID_SERIAL"):
        parser.error("Select the test device with ANDROID_SERIAL")
    with tempfile.TemporaryDirectory() as tmp:
        drill(Path(tmp),args)
