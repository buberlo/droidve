"""Reproduce the VM payload inventory from pinned local Debian archives."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import re
import subprocess
import tarfile

ROOT = Path(__file__).resolve().parents[1]
LOCK = ROOT / 'scripts/vm-packages.lock'
PREFIX = 'assets/licenses/vm/'


def sha(data):
    return hashlib.sha256(data).hexdigest()


def collect(work, output):
    stage = work/'apk'
    files = {f.relative_to(stage).as_posix(): sha(f.read_bytes())
             for pattern in ('lib/arm64-v8a/libvm_*', 'assets/qemu/*')
             for f in stage.glob(pattern) if f.is_file()}
    if not files or 'assets/qemu/links' not in files:
        raise ValueError('Prepare the Android VM payload first')
    by_hash = {}
    for path, digest in files.items():
        by_hash.setdefault(digest, []).append(path)
    packages = []
    notices = {}
    matched = set()
    shared = {}
    rows=LOCK.read_text().splitlines()
    for row in sorted(rows,key=lambda x:'termux-licenses_' not in x):
        digest, url = row.split()
        name = url.rsplit('/',1)[1]
        if not name.endswith('.deb'):
            continue
        package = name.split('_')[0]
        archive = work/(name if package=='qemu-efi-aarch64' else package+'.deb')
        if sha(archive.read_bytes()) != digest:
            raise ValueError('Package digest mismatch: '+name)
        source = subprocess.check_output(['tar','xOf',archive,'data.tar.*'])
        members = {}
        texts = {}
        with tarfile.open(fileobj=io.BytesIO(source),mode='r:*') as data:
            for member in data:
                path = member.name.removeprefix('./')
                is_notice = re.search(r'/share/doc/[^/]+/(?:copyright|license|copying)(?:[.][-\w]+)?$',path,re.I)
                if package=='termux-licenses':
                    if '/share/LICENSES/' in path and (member.isfile() or member.issym() or member.islnk()):
                        shared['../../LICENSES/'+Path(path).name]=data.extractfile(member).read()
                    continue
                if is_notice and member.issym():
                    content=shared[member.linkname]
                    texts[sha(content)+'.txt']=content
                    continue
                if not member.isfile():
                    continue
                if not is_notice and not any(x in path for x in ('/bin/','/lib/','/share/qemu/','/share/AAVMF/','/share/OVMF/')):
                    continue
                content=data.extractfile(member).read()
                if is_notice and content.strip():
                    texts[sha(content)+'.txt']=content
                for target in by_hash.get(sha(content),[]):
                    members.setdefault(target,[]).append(path)
        if members:
            matched.update(members)
            notices.update(texts)
            packages.append(dict(url=url,sha256=digest,files=members,notices=sorted(texts)))
    # These split packages carry no copyright file of their own. Retain
    # the exact-version companion reference for manual distribution review.
    companions={'libdw':'libelf','qemu-system-aarch64-headless':'qemu-common'}
    by_name={item['url'].rsplit('/',1)[1]:item for item in packages}
    for name,item in by_name.items():
        package,version=name.split('_',1)
        if not item['notices'] and package in companions:
            companion=companions[package]+'_'+version
            if companion in by_name and by_name[companion]['notices']:
                item['companion_for_review']=companion
    evidence=json.loads((ROOT/'scripts/vm-sources.json').read_text())
    required={name for name,item in by_name.items() if 'companion_for_review' in item}
    if set(evidence['packages']) != required:
        raise ValueError('Unexpected split package sources')
    for name,source in evidence['packages'].items():
        item=by_name[name]
        if (source['binary_sha256'] != item['sha256'] or
                source['companion'] != item['companion_for_review'] or not source['notices']):
            raise ValueError('Inconsistent upstream source for '+name)
        for digest in sorted(set(source['notices'].values())):
            if not re.fullmatch('[a-f0-9]{64}',digest):
                raise ValueError('Invalid notice digest')
            filename=digest+'.txt'
            body=(ROOT/'scripts/vm-notices'/filename).read_bytes()
            if sha(body)!=digest:
                raise ValueError('Invalid upstream notice for '+name)
            notices[filename]=body
            item['notices'].append(filename)
    missing=sorted(set(files)-matched-{'assets/qemu/links'})
    if missing:
        raise ValueError('Unmatched VM files: '+', '.join(missing))
    output.mkdir(parents=True,exist_ok=True)
    for name,content in notices.items():
        (output/name).write_bytes(content)
    result=dict(source_evidence=evidence,files=files,packages=packages,lock_sha256=sha(LOCK.read_bytes()),
                shared_notices=next(row for row in rows if 'termux-licenses_' in row),
                description='Byte matches against pinned package archives. links is generated. Companion references require separate review. This inventory does not establish redistribution permission.')
    (output/'components.json').write_text(json.dumps(result,sort_keys=True,indent=2)+'\n')
    print(len(files),'VM files,',len(packages),'binary packages,',len(notices),'distinct notices')
    for item in packages:
        if not item['notices']:
            print('Review missing notice:',item['url'].rsplit('/',1)[1])


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('work',type=Path)
    parser.add_argument('output',type=Path)
    args=parser.parse_args()
    collect(args.work,args.output)
