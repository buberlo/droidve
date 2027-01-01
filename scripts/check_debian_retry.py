"""Run the packaged fetch function with simulated APT outages and trust errors."""
from pathlib import Path
import subprocess
import tempfile

source = (Path(__file__).resolve().parents[1] / 'core/internal/protocol/packages/debian.sh').read_text()
fetch = source[source.index('    fetch() {'):source.index('    fetch update')]
with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    apt = root / 'apt-get'
    apt.write_text('''#!/bin/sh
echo call >> events
case "$1" in -o) ;; *) exit 98;; esac
case "$*" in *--allow-unauthenticated*) exit 99;; esac
case "$SCENARIO" in
    recovered) test -f partial && exit 0; touch partial;;
    signature) echo "E: Invalid signature" >&2;;
    hash) echo "Hash Sum mismatch" >&2;;
    syntax) echo "Invalid option" >&2; exit 100;;
esac
echo "Temporary failure resolving 'deb.debian.org'" >&2
exit 100
''')
    apt.chmod(0o700)
    script = '''set -eu
PATH="$PWD:$PATH"
sleep() { echo "$1" >> events; }
''' + fetch.replace('/opt/droidve-apt.err', './apt.err') + '\nfetch update\n'
    for mode, code, events in [
        ('recovered', 0, 'call 15 call'),
        ('offline', 100, 'call 15 call 30 call'),
        ('signature', 100, 'call'),
        ('hash', 100, 'call'),
        ('syntax', 100, 'call'),
    ]:
        (root/'events').write_text('')
        run = subprocess.run(['/bin/sh','-c',script], cwd=root, env={'PATH':'/usr/bin:/bin','SCENARIO':mode},
                             capture_output=True, text=True, timeout=5)
        if run.returncode != code or (root/'events').read_text().split() != events.split():
            raise RuntimeError(f'{mode} failed: {run.stderr}')
        print('PASS', mode)
