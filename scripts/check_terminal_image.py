"""Read the Terminal image metadata offline. Never extract or execute guest files."""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import tarfile


def inspect(path):
    digest = hashlib.sha256()
    with path.open('rb') as src:
        for chunk in iter(lambda: src.read(1024 * 1024), b''):
            digest.update(chunk)
    metadata = {}
    total = 0
    with tarfile.open(path, 'r|gz') as archive:
        for index, member in enumerate(archive):
            total += member.size
            if index >= 512 or total > 12 * 1024**3:
                raise ValueError('Image archive exceeds inspection limits')
            name = PurePosixPath(member.name).name
            if name not in ('vm_config.json', 'build_id'):
                continue
            if name in metadata or not member.isfile() or not 0 < member.size <= 65536:
                raise ValueError('Ambiguous or invalid metadata')
            metadata[name] = archive.extractfile(member).read().decode('utf-8').strip()
    config = json.loads(metadata['vm_config.json'])
    if not isinstance(config, dict) or type(config.get('protected')) is not bool:
        raise ValueError('Missing explicit protected VM setting')
    return dict(sha256=digest.hexdigest(), build=metadata.get('build_id'),
                protected=config['protected'], platform_version=config.get('platform_version'),
                kernel=config.get('kernel'), bootloader=config.get('bootloader'),
                protected_only_host=('Requires further verification' if config['protected']
                                     else 'Incompatible with protected-only virtualization'))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    args = parser.parse_args()
    try:
        print(json.dumps(inspect(args.archive), indent=2))
    except (OSError, EOFError, ValueError, KeyError, tarfile.TarError) as error:
        parser.exit(1, f'Cannot classify this image: {error}\n')
