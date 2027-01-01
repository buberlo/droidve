"""Verify the disposable rehearsal pair and runner before touching a device."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from check_release import inspect


def verify_pair(tools):
    signer = None
    builds = [('DroidVE-rehearsal.apk', 11, '1.0.0-rc.2')]
    if os.environ.get('DROIDVE_DASHBOARD_ONLY') != '1':
        builds.insert(0, ('previous.apk', 10, '1.0.0-rc.1'))
    for filename, code, name in builds:
        apk = Path(filename)
        actual, version, cert, issues = inspect(apk, tools, expected_package='de.droidve.rehearsal')
        if issues:
            raise ValueError(f'{filename} failed payload checks: {issues}')
        if (actual, version) != (code, name):
            raise ValueError('Unexpected rehearsal version')
        if signer is not None and cert != signer:
            raise ValueError('Rehearsal signer changed')
        signer = cert
        with apk.open('rb') as stream:
            print('Rehearsal payload verified', name, hashlib.file_digest(stream, 'sha256').hexdigest())
    runner = Path('test.apk')
    certs = subprocess.check_output([tools/'apksigner', 'verify', '--print-certs', runner], text=True)
    if re.findall(r'^Signer #\d+ certificate SHA-256 digest: ([a-f0-9]{64})$', certs, re.M) != [signer]:
        raise ValueError('Unexpected instrumentation signer')
    badge = subprocess.check_output([tools/'aapt', 'dump', 'badging', runner], text=True)
    if not badge.startswith("package: name='de.droidve.rehearsaltest' "):
        raise ValueError('Unexpected instrumentation package')
    print('Disposable signer matched the selected builds and instrumentation. Production signing unverified.')


if __name__ == '__main__':
    verify_pair(Path(os.environ['ANDROID_HOME'])/'build-tools/35.0.0')
