"""Audit signed DroidVE APKs locally before distribution. No device changes."""
import argparse
import hashlib
import os
import json
import tempfile
from collect_core_notices import collect
from pathlib import Path
import re
import subprocess
from zipfile import ZipFile


def vm_issues(archive):
    """Use the independently reviewed inventory, never paths provided by an APK."""
    prefix = 'assets/licenses/vm/'
    names = set(archive.namelist())
    payload = {name for name in names if name.startswith(('lib/arm64-v8a/libvm_', 'assets/qemu/')) and not name.endswith('/')}
    if not payload and not any(name.startswith(prefix) for name in names):
        return []
    expected = Path(__file__).with_name('vm-components.json').read_bytes()
    inventory = json.loads(expected)
    issues = []
    if inventory['lock_sha256'] != hashlib.sha256(Path(__file__).with_name('vm-packages.lock').read_bytes()).hexdigest():
        issues.append('VM package lock changed')
    if prefix+'components.json' not in names or archive.read(prefix+'components.json') != expected:
        issues.append('VM inventory missing or changed')
    if payload != set(inventory['files']):
        issues.append('VM file set changed')
    for name in sorted(payload.intersection(inventory['files'])):
        if hashlib.sha256(archive.read(name)).hexdigest() != inventory['files'][name]:
            issues.append('VM digest mismatch for '+name)
    for name in sorted({n for pkg in inventory['packages'] for n in pkg['notices']}):
        if prefix+name not in names or hashlib.sha256(archive.read(prefix+name)).hexdigest()+'.txt' != name:
            issues.append('VM notice missing or changed: '+name)
    return issues


def payload_issues(archive):
    """Check packaged attribution against the actual binaries on the build host."""
    lib = 'lib/arm64-v8a/'
    licenses = 'assets/licenses/'
    names = set(archive.namelist())
    issues = vm_issues(archive)
    base = 'assets/appliances/debian13-minimal-arm64.tar.gz'
    if base in names:
        images = Path(__file__).resolve().parents[1] / 'core/internal/controller/images.json'
        entry, = [item for item in json.loads(images.read_text()) if item['name'] == Path(base).name]
        if (archive.namelist().count(base) != 1 or archive.getinfo(base).file_size != entry['size']
                or hashlib.sha256(archive.read(base)).hexdigest() != entry['sha256']):
            issues.append('Debian base image mismatch')
    required = [lib + 'libdroidve_' + part + '.so' for part in ('core', 'runtime', 'extract')]
    required += [licenses + 'DroidVE/' + part for part in ('LICENSE', 'NOTICE')]
    if lib + 'libikernel.so' in names:
        required += [licenses + 'apple/' + part for part in ('LICENSE', 'LICENSES.txt', 'TRADEMARKS.md')]
    if lib + 'libpntsetup.so' in names:
        required += [licenses + 'windows/' + part for part in ('LICENSE', 'ADDITIONAL-TERMS.md')]
    for entry in required:
        if entry not in names or not archive.getinfo(entry).file_size:
            issues.append('Missing or empty ' + entry)
    core = lib + 'libdroidve_core.so'
    if core in names:
        try:
            with tempfile.TemporaryDirectory() as work:
                binary = Path(work) / 'core.so'
                binary.write_bytes(archive.read(core))
                output = Path(work) / 'notices'
                collect(binary, output)
                for filename in ('components.json', 'NOTICES.txt'):
                    if archive.read(licenses + 'core/' + filename) != (output / filename).read_bytes():
                        issues.append('Core notice mismatch in ' + filename)
        except (KeyError, OSError, ValueError, subprocess.CalledProcessError, IndexError):
            issues.append('Cannot reproduce core notices. Check build toolchain, module cache and packaged files')
    if any(n.startswith((lib + 'libdveuml_', licenses + 'uml/')) for n in names):
        try:
            sources = json.loads(archive.read(licenses + 'uml/sources.json'))
            if not archive.read(licenses + 'uml/GPL-2.0.txt').strip():
                issues.append('Empty UML license')
            for part in ('kernel', 'stub'):
                digest = hashlib.sha256(archive.read(lib + 'libdveuml_' + part + '.so')).hexdigest()
                if digest != sources['components'][part]:
                    issues.append('UML digest mismatch for ' + part)
        except (KeyError, TypeError, ValueError):
            issues.append('Incomplete UML provenance')
    return issues


def inspect(apk, tools, *, expected_package="de.droidve.app"):
    def run(tool, *args):
        return subprocess.check_output([tools / tool, *args, apk], text=True)
    signature = run('apksigner', 'verify', '--verbose', '--print-certs')
    certs = re.findall(r'^Signer #\d+ certificate SHA-256 digest: ([a-f0-9]{64})$', signature, re.M)
    if len(certs) != 1:
        raise ValueError('Expected a single signing certificate')
    badge = run('aapt', 'dump', 'badging')
    package = re.search(r"^package: name='([^']+)' versionCode='(\d+)' versionName='([^']*)'", badge, re.M)
    if not package or package[1] != expected_package:
        raise ValueError('Unexpected Android package')
    issues = []
    if 'application-debuggable' in badge.splitlines():
        issues.append('Debuggable application')
    if re.search(r'^Signer #\d+ certificate DN: .*debug', signature, re.I | re.M):
        issues.append('Debug signing identity')
    if not re.search(r'^Verified using v[23] scheme .*: true$', signature, re.M):
        issues.append('Missing verified v2 or v3 signature')
    if re.search(r'(^|[-.])(dev|debug|lab|snapshot)', package[3], re.I):
        issues.append('Development version name')
    with ZipFile(apk) as archive:
        issues.extend(payload_issues(archive))
        names = archive.namelist()
        if len(set(names)) != len(names):
            issues.append('Duplicate ZIP entry')
        if any(n.lower().endswith(('.keystore', '.jks', '.p12', '.apk', '.dvebackup')) for n in names):
            issues.append('Unexpected private store, installer or backup')
    return int(package[2]), package[3], certs[0], issues


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('apk', type=Path)
    parser.add_argument('--tools', type=Path, default=Path(os.getenv('ANDROID_HOME', ''))/'build-tools/35.0.0')
    parser.add_argument('--previous', type=Path, help='Trusted prior release for in-place upgrades')
    parser.add_argument('--signer', help='Expected signing certificate SHA-256 fingerprint')
    args = parser.parse_args()
    version, name, signer, issues = inspect(args.apk, args.tools)
    print(f'DroidVE {name} (versionCode {version})')
    with args.apk.open('rb') as f:
        print('APK SHA-256', hashlib.sha256(f.read()).hexdigest())
    print('Certificate SHA-256', signer)
    if args.previous:
        old, _, prior, warnings = inspect(args.previous, args.tools)
        if warnings:
            issues.append('Prior artifact failed release checks')
        if version <= old:
            issues.append('Version code must increase for a published upgrade')
        if prior != signer:
            issues.append('Signing certificate changed. Review signing lineage separately')
    if args.signer and signer != args.signer.lower().replace(':', ''):
        issues.append('Unexpected signing certificate')
    if not (args.previous or args.signer):
        issues.append('Signer unconfirmed. Compare with a trusted previous APK or certificate fingerprint')
    for issue in issues:
        print('HOLD:', issue)
    return int(bool(issues))


if __name__ == '__main__':
    raise SystemExit(main())
