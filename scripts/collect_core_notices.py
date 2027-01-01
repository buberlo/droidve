"""Collect notices for the exact Go modules listed by the compiled ARM64 core."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess


def go(*args):
    return subprocess.check_output(['go', *map(str, args)], text=True).strip()


def collect(binary, destination):
    metadata = go('version', '-m', binary).splitlines()
    toolchain = metadata[0].rsplit(': ', 1)[-1]
    if toolchain != go('env', 'GOVERSION'):
        raise ValueError('Use the same Go toolchain that built the core')
    cache = Path(go('env', 'GOMODCACHE')).resolve()
    goroot = Path(go('env','GOROOT'))
    if goroot.name=='libexec' and not (goroot/'LICENSE').exists():
        goroot=goroot.parent
    modules = [('Go', toolchain, '', goroot)]
    for line in metadata:
        parts = line.split()
        if not parts:
            continue
        if parts[0] == '=>':
            raise ValueError('Review replacement modules before packaging')
        if parts[0] != 'dep':
            continue
        _, name, version, checksum = parts
        if not re.fullmatch(r'[A-Za-z0-9._~+/-]+', name) or not re.fullmatch(r'v[0-9a-zA-Z.+-]+', version):
            raise ValueError('Invalid module metadata')
        key = re.sub('[A-Z]', lambda m: '!' + m.group().lower(), name)
        folder = (cache / (key + '@' + version)).resolve()
        if not folder.is_relative_to(cache) or not checksum.startswith('h1:'):
            raise ValueError('Unverified module location')
        modules.append((name, version, checksum, folder))
    if len(modules) < 2:
        raise ValueError('No module information in the binary')
    files = []
    sections = []
    for name, version, checksum, folder in modules:
        notices = sorted(f for f in folder.iterdir() if f.is_file() and not f.is_symlink()
                         and f.name.lower().startswith(('license', 'copying', 'notice')))
        if not any(f.name.lower().startswith(('license','copying')) for f in notices):
            raise ValueError(f'Missing license for {name} {version}')
        digests = {}
        for f in notices:
            data = f.read_bytes()
            digests[f.name] = hashlib.sha256(data).hexdigest()
            sections.append(f'{name} {version} · {f.name}\n\n'.encode() + data)
        files.append(dict(module=name, version=version, checksum=checksum, notices=digests))
    destination.mkdir(parents=True, exist_ok=True)
    (destination / 'NOTICES.txt').write_bytes(b'\n\n'.join(sections))
    report = dict(core_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(), components=files)
    (destination / 'components.json').write_text(json.dumps(report, indent=2) + '\n')
    print(f'Collected notices for Go and {len(files)-1} modules')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('destination', type=Path)
    args = parser.parse_args()
    collect(args.binary, args.destination)
