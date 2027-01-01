"""Check the trusted worker protocol and independent process lifetimes."""
from pathlib import Path
import subprocess
import sys

worker = str(Path(sys.argv[1]).resolve())


def start():
    return subprocess.Popen([worker], stdin=subprocess.PIPE, stdout=subprocess.PIPE)


def exchange(p, command, expected):
    p.stdin.write(command)
    p.stdin.flush()
    assert p.stdout.readline().strip() == expected


with start() as first, start() as second:
    for child in (first, second):
        assert child.stdout.readline().strip() == f"READY {child.pid}".encode()
        exchange(child, b"?", b"0 0")
    exchange(first, b"F", b"FILE 74")
    exchange(first, b"A", b"65 0")
    exchange(first, b"S", b"65 1")
    exchange(second, b"B", b"66 0")
    exchange(first, b"?", b"65 1")
    first.stdin.write(b"Q")
    first.stdin.flush()
    assert first.wait(timeout=5) == 65
    exchange(second, b"?", b"66 0")
    second.kill()
    assert second.wait(timeout=5) < 0

for data, code in [(b"", 0), (b"Z", 5), (b"BQ", 66)]:
    result = subprocess.run([worker], input=data, capture_output=True, timeout=5)
    assert result.returncode == code and not result.stderr, result

print("PASS: worker state, independent exits, EOF and invalid command")
