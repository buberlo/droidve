"""Stage the pinned, standalone ARM64 UML kernel and kernel stub only."""
from pathlib import Path
import hashlib
import json
import shutil
import sys
import tempfile
import urllib.request
import zipfile

BETA = 'https://github.com/ecooxai/droidx/releases/download/v0.1-beta/droidx-beta.apk'
EXPECTED = '9b3cfb68cec599f8064b5fc30386da57eaf063e183dbea3ee7e47fc516d9afc4'
KERNEL = {
    'kernel': '734817407102450903011a5cb46cd7fd09dade606f84fdf9ed2a1c23221debc2',
    'stub': '699d7cefff7d2f82721323e47c6050433a93555fe45e52a76311901d490e714c',
}


def digest(file):
    h = hashlib.sha256()
    with file.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b''):
            h.update(chunk)
    return h.hexdigest()


def stage(work, apk):
    cache = work / 'droidx'
    cache.mkdir(parents=True, exist_ok=True)
    source = cache / 'beta.apk'
    if not source.exists():
        with tempfile.TemporaryDirectory(dir=cache) as tmp:
            download = Path(tmp) / 'release'
            with urllib.request.urlopen(BETA, timeout=120) as response, download.open('wb') as dst:
                if not response.url.startswith('https://'):
                    raise ValueError('DroidX download requires HTTPS')
                shutil.copyfileobj(response, dst)
            if digest(download) != EXPECTED:
                raise ValueError('Unexpected DroidX release')
            download.rename(source)
    if digest(source) != EXPECTED:
        raise ValueError('DroidX release digest mismatch')
    lib = apk / 'lib/arm64-v8a'
    lib.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(source) as bundle:
        for component, sha in KERNEL.items():
            data = bundle.read(f'lib/arm64-v8a/libldroid-{component}.so')
            if hashlib.sha256(data).hexdigest() != sha:
                raise ValueError('DroidX kernel component digest mismatch')
            (lib / f'libdveuml_{component}.so').write_bytes(data)
    licenses = apk / 'assets/licenses/uml'
    licenses.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(Path(__file__).parent / 'uml-lab/GPL-2.0.txt', licenses / 'GPL-2.0.txt')
    (licenses / 'sources.json').write_text(json.dumps({
        'release': BETA, 'sha256': EXPECTED, 'components': KERNEL,
        'kernel': 'https://github.com/zalexdev/linux-um-arm64/tree/32e5e10b81d8882bdaf77b71e4106a941840c750',
        'kernel_archive': 'https://github.com/zalexdev/linux-um-arm64/archive/32e5e10b81d8882bdaf77b71e4106a941840c750.tar.gz',
        'patches': 'https://github.com/ecooxai/droidx/tree/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel/patches',
        'config': [
            'https://github.com/ecooxai/droidx/blob/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel/ldroid.config',
            'https://github.com/ecooxai/droidx/blob/bc0e3cc6db913328006a3f4760c62a4f32731f27/kernel/arm64.config'
        ],
        'build_script': 'https://github.com/ecooxai/droidx/blob/bc0e3cc6db913328006a3f4760c62a4f32731f27/scripts/build-kernel.sh',
        'corresponding_source': 'third_party/droidx-uml-kernel in the DroidVE repository',
        'license': 'GPL-2.0-only'
    }, indent=2)+'\n')
    print('Verified standalone ARM64 UML kernel and stub')


if __name__ == '__main__':
    stage(Path(sys.argv[1]), Path(sys.argv[2]))
