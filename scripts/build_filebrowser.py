"""Build the File Browser service image from pinned ARM64 inputs."""
import argparse
import hashlib
import io
import json
import tarfile
import tempfile
import urllib.request
from pathlib import Path

BASE = 'd3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2'
APP = 'c55b3450b6ac07ef73b5b49f0b2955a8e755100b71af1df73f9e5d25b12fd27a'
VERSION = '2.63.23'
START = b"""#!/bin/sh
set -eu
umask 077
cd /var/lib/filebrowser
export GODEBUG=asyncpreemptoff=1
app=/opt/filebrowser/filebrowser
if [ ! -f app.db ]; then
    DVE_INITIAL_PASSWORD=$(cat .initial)
    rm -f bootstrap.db
    "$app" -d bootstrap.db config init --root /srv/files
    "$app" -d bootstrap.db users add admin "$DVE_INITIAL_PASSWORD" --perm.admin
    mv bootstrap.db app.db
fi
rm -f .initial
unset DVE_INITIAL_PASSWORD
exec "$app" -d app.db --address 127.0.0.1 --port "${DVE_HTTP_PORT:-13002}" --root /srv/files
"""

def digest(path):
    with path.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()

def build(directory, archive):
    base = directory / 'debian13-minimal-arm64.tar.gz'
    if digest(base) != BASE or digest(archive) != APP:
        raise ValueError('Unexpected ARM64 image or upstream artifact digest')
    name = 'filebrowser-2.63.23-r2-arm64.tar.gz'
    with tempfile.TemporaryDirectory(dir=directory) as tmp:
        target = Path(tmp) / name
        with tarfile.open(target, 'w:gz', compresslevel=3) as out, tarfile.open(base) as src, tarfile.open(archive) as upstream:
            for entry in src:
                out.addfile(entry, src.extractfile(entry) if entry.isfile() else None)
            for path in ('opt/filebrowser','srv/files','var/lib/filebrowser'):
                entry = tarfile.TarInfo(path)
                entry.type, entry.mode = tarfile.DIRTYPE, 0o755
                out.addfile(entry)
            for path in ('filebrowser','LICENSE','start.sh'):
                data = START if path=='start.sh' else upstream.extractfile(path).read()
                entry = tarfile.TarInfo('opt/filebrowser/'+path)
                entry.size, entry.mode = len(data), 0o644 if path=='LICENSE' else 0o755
                out.addfile(entry, io.BytesIO(data))
        manifest = dict(apiVersion='droidve/v1',kind='Appliance',
            metadata=dict(name='filebrowser',displayName='File Browser',version=VERSION,category='Private Cloud',description='Authenticated file manager for a private directory.'),
            runtime=dict(adapter='linux-pocketlinux',arch='arm64',base='debian-13',fakeroot=False),
            image=dict(url='controller:///api/v1/images/'+name,sha256=digest(target)),
            start=dict(command=['/opt/filebrowser/start.sh'],workdir='/var/lib/filebrowser',env=dict(DVE_HTTP_PORT='13002')),
            ports=[dict(name='http',guest=13002)],resources=dict(memoryTargetMiB=256))
        meta=Path(tmp)/'filebrowser.yaml'
        meta.write_text(json.dumps(manifest,indent=2))
        target.replace(directory/name)
        meta.replace(directory/meta.name)

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('images',type=Path)
    parser.add_argument('--archive',type=Path)
    args=parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        artifact=args.archive or Path(tmp)/'upstream.tgz'
        if not args.archive:
            urllib.request.urlretrieve(f'https://github.com/filebrowser/filebrowser/releases/download/v{VERSION}/linux-arm64-filebrowser.tar.gz',artifact)
        build(args.images,artifact)
