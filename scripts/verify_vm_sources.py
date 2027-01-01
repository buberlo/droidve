"""Verify matching upstream archives and Termux recipes without executing package scripts."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import tarfile

HERE = Path(__file__).resolve().parent
REV = 'c9944c13f5ee3331ef6c4584c3e874d2b9e4ae3f'
RECIPES = ('termux.tar.gz', 'https://codeload.github.com/termux/termux-packages/tar.gz/'+REV,
           'd248d4a44208f30e805b80793b7cef23535d871699a1562cde18d0fc433e176d')
SOURCES = {
    'libdw': ('libelf', '0.197', 'lib/libdw*.so*',
              'https://sourceware.org/elfutils/ftp/0.197/elfutils-0.197.tar.bz2',
              '1fdf525f22dcf796d99a99ba3ea00a1f7b1ae5421bc62e8443a708920b99b904',
              ['COPYING','COPYING-GPLV2','COPYING-LGPLV3','AUTHORS']),
    'qemu-system-aarch64-headless': ('qemu-system-x86-64-headless', '1:11.1.4', 'bin/qemu-system-aarch64',
              'https://download.qemu.org/qemu-11.1.4.tar.xz',
              '2ec793f6eb71425797906837e05f7539df2ba580810d5bcfcbb06f2dc9b07458',
              ['COPYING','COPYING.LIB','LICENSE']),
}


def verified(cache, filename, url, expected, fetch):
    path = cache / filename
    if not path.exists() and fetch:
        part = path.with_suffix(path.suffix+'.partial')
        subprocess.run(['curl','-fLsS','--proto','=https','--proto-redir','=https',
                        '--retry','2','--max-time','1800','-C','-',url,'-o',part],check=True)
    else:
        part = path
    with part.open('rb') as stream:
        if hashlib.file_digest(stream,'sha256').hexdigest() != expected:
            raise ValueError('Source digest mismatch: '+filename)
    if part != path:
        part.replace(path)
    return path


def verify(cache, fetch, export=None):
    cache.mkdir(parents=True,exist_ok=True)
    recipes = verified(cache,*RECIPES,fetch)
    inventory = json.loads((HERE/'vm-components.json').read_text())
    packages = {p['url'].split('/')[-1]:p for p in inventory['packages']}
    result = {'recipes':{'revision':REV,'url':RECIPES[1],'sha256':RECIPES[2]},'packages':{}}
    with tarfile.open(recipes) as tree:
        for name,(parent,version,pattern,url,digest,files) in SOURCES.items():
            package = name+'_'+version+'_aarch64.deb'
            record = packages[package]
            prefix = 'termux-packages-'+REV+'/packages/'+parent+'/'
            build = tree.extractfile(prefix+'build.sh').read().decode()
            split = tree.extractfile(prefix+name+'.subpackage.sh').read().decode()
            if pattern not in split or 'TERMUX_PKG_VERSION="'+version+'"' not in build or 'TERMUX_PKG_SHA256='+digest not in build:
                raise ValueError('Recipe mismatch: '+name)
            companion = record['companion_for_review']
            if not packages[companion]['notices']:
                raise ValueError('No companion notice')
            if not companion.startswith(parent+'_'):
                tree.getmember(prefix+companion.split('_')[0]+'.subpackage.sh')
            archive = verified(cache,url.split('/')[-1],url,digest,fetch)
            directory = archive.name.split('.tar.')[0]
            notices = {}
            with tarfile.open(archive,mode='r|*') as tar:
                for member in tar:
                    if member.isfile() and member.name in {directory+'/'+f for f in files}:
                        body = tar.extractfile(member).read()
                        if body.strip():
                            notices[member.name] = hashlib.sha256(body).hexdigest()
                            if export is not None:
                                export.mkdir(parents=True, exist_ok=True)
                                (export / (notices[member.name]+'.txt')).write_bytes(body)
            if len(notices)!=len(files):
                raise ValueError('Missing notices in '+directory+': '+str(sorted(notices)))
            result['packages'][package] = dict(source=url,sha256=digest,binary_sha256=record['sha256'],
                companion=companion,recipe='packages/'+parent,notices=notices,
                patches=sorted(m.name.removeprefix(prefix) for m in tree if m.name.startswith(prefix) and m.name.endswith('.patch')))
    return result


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('cache',type=Path)
    parser.add_argument('--fetch',action='store_true',help='Download missing pinned inputs over HTTPS')
    parser.add_argument('--export',type=Path,help='Save verified notice contents by digest')
    args=parser.parse_args()
    print(json.dumps(verify(args.cache,args.fetch,args.export),sort_keys=True,indent=2))
