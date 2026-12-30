#!/usr/bin/env bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
work="${DROIDVE_WORK_DIR:-$root/.droidve-work}"
export TMPDIR=$work/tmp/plx-test
mkdir -p "$TMPDIR"
if [[ ! -w $work && ! -w $work/build ]]; then work=$repo/.runtime-work; fi
runtime=$work/out/host/droidve-runtime
if [[ ! -x $runtime ]]; then "$repo/scripts/build_runtime.sh" --host; fi
run=$(mktemp -d "$TMPDIR/run.XXXXXXXX")
trap 'rm -rf "$run"' EXIT
cc -Wall -Wextra -O2 -static "$repo/runtime/tests/server.c" -o "$run/server"
python3 - "$runtime" "$run" "$@" <<'PY'
import concurrent.futures
import os
from pathlib import Path
import select
import shutil
import signal
import socket
import subprocess
import sys
import time

runtime, base, *args = sys.argv[1:]
if args not in ([], ["--pipes"]):
    sys.exit("Usage: test_multi_instance.sh [--pipes]")
pipes = bool(args)
ports = {"inst1": 13001, "inst2": 18001}
roots = {name: Path(base) / name for name in ports}
guests = {}
for root in roots.values():
    (root / "tmp").mkdir(parents=True)
    shutil.copy2(Path(base) / "server", root / "server")


def start(name):
    cmd = [runtime, "--root", roots[name], "--instance-id", name, "--hostname", "node-" + name]
    if name == "inst1":
        cmd += ["--cwd", "/tmp"]
    cmd += ["--", "/server", str(ports[name]), "--pipes" if pipes else "--tcp"]
    guests[name] = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                    env={"DROIDVE_INSTANCE_ID": "stale", "PATH": "/bin"})


def request(name):
    proc = guests[name]
    deadline = time.monotonic() + 5
    while True:
        if proc.poll() is not None:
            raise RuntimeError(f"{name} exited with {proc.returncode}")
        if pipes:
            proc.stdin.write(b"?")
            proc.stdin.flush()
            if not select.select([proc.stdout], [], [], 5)[0]:
                raise TimeoutError(name)
            reply = proc.stdout.readline()
        else:
            try:
                with socket.create_connection(("127.0.0.1", ports[name]), timeout=2) as conn:
                    conn.sendall(b"?")
                    with conn.makefile("rb") as stream:
                        reply = stream.readline()
            except ConnectionRefusedError:
                if time.monotonic() >= deadline:
                    raise
                time.sleep(0.03)
                continue
        cwd = "/tmp" if name == "inst1" else "/"
        expected = f"{name} node-{name} {cwd} {proc.pid}\n".encode()
        if reply != expected or os.getpgid(proc.pid) != proc.pid:
            raise RuntimeError(f"{name} unexpected reply or process group: {reply!r}")
        return


def check_both():
    with concurrent.futures.ThreadPoolExecutor(2) as pool:
        list(pool.map(request, ports))
    for name, root in roots.items():
        if (root / "tmp/owner").read_text() != name:
            raise RuntimeError("rootfs marker mismatch")
        if not (root / f"dev/shm/.plx-sysv-{name}-1").exists():
            raise RuntimeError("missing private SHM backing")


def stop(name):
    proc = guests[name]
    os.killpg(proc.pid, signal.SIGTERM)
    if proc.wait(timeout=5) != 0:
        raise RuntimeError(f"{name} failed to shut down cleanly")
    try:
        os.killpg(proc.pid, 0)
    except ProcessLookupError:
        pass
    else:
        raise RuntimeError(f"{name} left a process behind")
    if list((roots[name] / "dev/shm").iterdir()):
        raise RuntimeError(f"{name} leaked SHM")
    del guests[name]


try:
    start("inst1")
    start("inst2")
    check_both()
    stop("inst1")
    request("inst2")
    start("inst1")
    check_both()
    stop("inst1")
    stop("inst2")
finally:
    for proc in guests.values():
        try:
            os.killpg(proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            proc.kill()
        proc.wait(timeout=5)
print("PASS: concurrent guests, restart, rootfs, SHM, hostname, cwd and group SIGTERM",
      "(pipes only, sockets untested)" if pipes else "(TCP and abstract UNIX sockets)")
PY
