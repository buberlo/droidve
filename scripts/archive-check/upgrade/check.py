from pathlib import Path
import hashlib, subprocess, re, os, json, base64
if not __debug__:
    raise SystemExit('Run without Python optimization')
if not os.environ.get('ANDROID_SERIAL'):
    raise SystemExit('Select an isolated test device with ANDROID_SERIAL')

def adb(*args):
    return subprocess.check_output(['adb', *args], text=True).strip()
pkg = 'de.droidve.rehearsal'
test = pkg + 'test'
old = 'previous.apk'
new = 'DroidVE-rehearsal.apk'
runner = 'test.apk'

def verify(p, f):
    path = adb('shell', 'pm', 'path', p).removeprefix('package:')
    assert path.endswith('/base.apk') and adb('shell', 'sha256sum', path).split()[0] == hashlib.sha256(Path(f).read_bytes()).hexdigest()

def install(p, f):
    assert 'Success' in adb('install', '--no-incremental', *(['-r'] if f == new else []), f)
    verify(p, f)
    owned[p] = f
    print('Verified', p, hashlib.sha256(Path(f).read_bytes()).hexdigest(), flush=True)

def remove(p, f):
    verify(p, f)
    assert 'Success' in adb('uninstall', p)
    del owned[p]

def check(phase, version, archive=None, method="password"):
    args = ['-e', 'archive', archive] if archive else []
    if archive:
        args += ['-e','method',method]
    if phase == 'policy':
        packages = Path(__file__).resolve().parents[3] / 'core/internal/protocol/packages'
        cloud = next(item for item in json.loads((packages/'index.json').read_text()) if item['id']=='nextcloud')
        digest = hashlib.sha256((packages/'gitea.sh').read_bytes()).digest()
        args += ['-e', 'gitDigest', base64.b64encode(digest).decode(), '-e', 'cloudDigest', cloud['sha256']]
    result = adb('shell', 'am', 'instrument', '-w', '-e', 'phase', phase, '-e', 'recipient', Path('pub').read_text().strip(), *args, test + '/de.droidve.app.Upgrade')
    if phase + ' ' + version + ' PASS' not in result:
        Path('error.log').write_text(re.sub('archive=.*', 'archive=omitted', result))
        # Keep the exported archive and credentials out of build output.
        lines = re.findall(r'Upgrade\.java:\d+', result)
        raise RuntimeError(phase + ' ' + ', '.join(lines[:4]))
    if phase == 'console':
        print(version, '· six synthetic panels · idle revoke, peer revoke, clipboard expiry and reuse under 2s', flush=True)
        return
    if phase == 'policy':
        print(version, '· Gitea automatic, Nextcloud manual, encrypted trial restore and rollback passed', flush=True)
        return
    if phase == 'restore':
        print(version, '·', method, '· wrong credential, truncation, damage and low space rejected before import', flush=True)
    print(version, '·', phase + (' via '+method if archive else ''), '· New worker paired, old grants denied' if phase=='loss' else '· Worker reconnected, old session and token denied' if phase.startswith('reset') else '· HTTPS credentials and worker RPC verified')
    if phase == 'export':
        return re.search('archive=([A-Za-z0-9+/=]+)', result)[1]
v1 = '1.0.0-rc.1'
v2 = '1.0.0-rc.2'
assert not adb('shell', 'pm', 'list', 'packages', pkg)
pid = adb('shell', 'pidof de.droidve.app || true')
owned = {}
try:
    dashboard_only = os.environ.get('DROIDVE_DASHBOARD_ONLY') == '1'
    if dashboard_only:
        assert os.environ.get('DROIDVE_DASHBOARD_RECORDINGS')
        install(pkg, new)
        install(test, runner)
    else:
        install(pkg, old)
        install(test, runner)
        check('seed', v1)
        install(pkg, new)
        check('upgrade', v2)
    if os.environ.get('DROIDVE_LINUX_CHECK') == '1':
        assert dashboard_only
        subprocess.run([os.environ['DROIDVE_DASHBOARD_PYTHON'], str(Path(__file__).with_name('linux.py')),
                        hashlib.sha256(Path(new).read_bytes()).hexdigest()],check=True)
    elif os.environ.get('DROIDVE_DASHBOARD_RECORDINGS'):
        subprocess.run([os.environ['DROIDVE_DASHBOARD_PYTHON'], str(Path(__file__).with_name('dashboard.py')), test, v2, hashlib.sha256(Path(new).read_bytes()).hexdigest()], check=True)
    if dashboard_only:
        remove(test, runner)
        remove(pkg, new)
        assert pid == adb('shell', 'pidof de.droidve.app || true')
        print('Test packages removed · main server process unchanged')
        raise SystemExit(0)
    if os.environ.get('DROIDVE_CONSOLE_CHECK','1') == '1':
        check('console', v2)
    if os.environ.get('DROIDVE_BROWSER_CHECK'):
        subprocess.run([os.environ['DROIDVE_BROWSER_CHECK'], str(Path(__file__).with_name('browsers.py')), test, v2], check=True)
    check('policy', v2)
    if os.environ.get('DROIDVE_WGCHECK'):
        import tunnel
        tunnel.run(test, v2)
    a = check('export', v2)
    assert len(a) > 500
    remove(pkg, new)
    for method in ('password','kit'):
        install(pkg, old)
        check('restore', v1, a, method)
        check('restored', v1)
        remove(pkg, old)
        install(pkg, new)
        check('reset', v2, a, method)
        check('reset-reopen', v2)
        remove(pkg, new)
        install(pkg, new)
        check('loss', v2, a, method)
        remove(pkg, new)
    remove(test, runner)
    assert pid == adb('shell', 'pidof de.droidve.app || true')
    print('Test packages removed · main server process unchanged')
finally:
    # Only remove packages installed and digest-checked by this invocation.
    for package in (test, pkg):
        if package in owned:
            remove(package, owned[package])
