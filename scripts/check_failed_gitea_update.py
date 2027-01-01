"""Build the exit-42 launcher only inside a temporary copy and run the Astra recovery drill.

Set ANDROID_SERIAL and CC (Android NDK ARM64 clang). Supply a runtime directory
containing droidve-runtime and droidve-extract, the pinned Gitea archive and a
private recording directory. Requires the same tools as check_scheduled_update.py.
"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('runtime', type=Path)
    parser.add_argument('archive', type=Path)
    parser.add_argument('recordings', type=Path)
    args = parser.parse_args()
    if not os.environ.get('ANDROID_SERIAL') or not os.environ.get('CC'):
        parser.error('Select the Astra and the Android ARM64 compiler')
    scripts = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory(prefix='droidve-rollback-') as name:
        work = Path(name)
        core = shutil.copytree(scripts.parent / 'core', work / 'core')
        launcher = core / 'internal/protocol/packages/gitea.sh'
        launcher.write_text('#!/bin/sh\nset -eu\necho incompatible > /var/lib/gitea/data/fixture-migration\nexit 42\n')
        binary = work / 'broken-launcher.test'
        env = dict(os.environ, GOOS='android', GOARCH='arm64', CGO_ENABLED='1', GOWORK='off')
        subprocess.run(['go', 'build', '-trimpath', '-o', binary, './cmd/droidve'],
                       cwd=core, env=env, check=True)
        print('Isolated test build SHA-256', hashlib.sha256(binary.read_bytes()).hexdigest(), flush=True)
        subprocess.run([sys.executable, scripts / 'check_scheduled_update.py', binary,
                        args.recordings, '--broken-launcher', args.runtime, args.archive], check=True)


if __name__ == '__main__':
    main()
