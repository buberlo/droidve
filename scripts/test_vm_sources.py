"""Offline cross-check of VM source records, notice bytes and rejected altered input."""
import argparse
import json
from pathlib import Path
import tempfile

from verify_vm_sources import HERE, SOURCES, verified, verify


def check(cache):
    with tempfile.TemporaryDirectory() as work:
        root = Path(work)
        exported = root / 'notices'
        actual = verify(cache, False, exported)
        inventory = json.loads((HERE / 'vm-components.json').read_text())
        pinned = json.loads((HERE / 'vm-sources.json').read_text())
        if actual != pinned or actual != inventory['source_evidence']:
            raise ValueError('VM source evidence differs from verified inputs')
        local = HERE / 'vm-notices'
        if {p.name for p in exported.iterdir()} != {p.name for p in local.iterdir()}:
            raise ValueError('VM upstream notice set differs')
        for path in exported.iterdir():
            if path.read_bytes() != (local / path.name).read_bytes():
                raise ValueError('VM upstream notice differs: '+path.name)
        for package in inventory['packages']:
            name = package['url'].rsplit('/', 1)[1]
            if not package['notices']:
                raise ValueError('No notices for '+name)
            if name in actual['packages']:
                record = actual['packages'][name]
                expected = sorted({digest+'.txt' for digest in record['notices'].values()})
                if package['notices'] != expected:
                    raise ValueError('Notice mapping differs for '+name)
                print('PASS source and notices', name)
        for _, _, _, url, digest, _ in SOURCES.values():
            filename = url.rsplit('/', 1)[1]
            (root / filename).write_bytes(b'truncated')
            try:
                verified(root, filename, url, digest, False)
            except ValueError as exc:
                if str(exc) != 'Source digest mismatch: '+filename:
                    raise
                print('PASS rejected damaged archive', filename)
            else:
                raise ValueError('Accepted damaged archive '+filename)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('cache', type=Path)
    check(parser.parse_args().cache)
