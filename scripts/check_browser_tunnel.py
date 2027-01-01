"""Check an isolated DroidVE WireGuard grant in disposable Firefox profiles.

Call check() from the lab harness with a verified test CA and a short-lived
test administrator password. Never use a production browser profile.
"""
import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import Error, sync_playwright


def check(ca, password, dashboard_port, proxy_port, *, negative=True, active_test=None):
    if not __debug__ or not password or not all(0 < p <= 65535 for p in (dashboard_port, proxy_port)):
        raise ValueError('Invalid test setup')
    url = f'https://10.210.77.1:{dashboard_port}'
    prefs = {
        'network.proxy.type': 2,
        'network.proxy.autoconfig_url': f'http://127.0.0.1:{proxy_port}/proxy.pac',
        'network.proxy.failover_direct': False,
        'security.enterprise_roots.enabled': False,
        'signon.rememberSignons': False,
        'browser.cache.disk.enable': False,
    }
    env = os.environ.copy()
    if env.get('DVE_NSS_LIBS'):
        env['DYLD_LIBRARY_PATH'] = env['DVE_NSS_LIBS']
    firefox_env = os.environ.copy()
    if os.environ.get('DVE_FIREFOX_HOME'):
        home = Path(os.environ['DVE_FIREFOX_HOME']).resolve()
        (home/'Library/Application Support/Firefox/Profiles').mkdir(parents=True, exist_ok=True)
        firefox_env.update(HOME=str(home), CFFIXED_USER_HOME=str(home), MOZ_LEGACY_PROFILES='1')
    with sync_playwright() as pw:
        for trusted in ([False, True] if negative else [True]):
            with tempfile.TemporaryDirectory(prefix='dve-firefox-') as tmp:
                if trusted:
                    tool = [env.get('DVE_CERTUTIL', 'certutil'), '-d', 'sql:'+tmp]
                    subprocess.run(tool+['-N', '--empty-password'], check=True, env=env)
                    subprocess.run(tool+['-A', '-n', 'Disposable DroidVE lab', '-t', 'C,,',
                                         '-i', str(Path(ca).resolve())], check=True, env=env)
                ctx = pw.firefox.launch_persistent_context(str(Path(tmp).resolve()), headless=True, env=firefox_env,
                    firefox_user_prefs=prefs, ignore_https_errors=False)
                try:
                    page = ctx.pages[0] if ctx.pages else ctx.new_page()
                    page.set_default_timeout(12000)
                    if not trusted:
                        try:
                            page.goto(url+'/')
                        except Error as exc:
                            if 'SEC_ERROR_UNKNOWN_ISSUER' not in str(exc):
                                raise
                            print('Firefox rejected the untrusted test CA PASS', flush=True)
                        else:
                            raise AssertionError('Untrusted dashboard accepted')
                        continue
                    assert page.goto(url+'/').status == 200
                    page.locator('#login-user').fill('admin')
                    page.locator('#login-pass').fill(password)
                    with page.expect_response(lambda r:r.url==url+'/api/v1/auth/login') as result:
                        page.locator('#login-form button[type=submit]').click()
                    assert result.value.ok
                    page.wait_for_selector('#login-overlay',state='hidden')
                    assert page.evaluate("async()=> (await fetch('/api/v1/auth/me')).ok")
                    assert page.evaluate("async()=> (await fetch('/api/v1/cluster/resources')).ok")
                    print('Firefox trusted CA, login and resource inventory PASS', flush=True)
                    if active_test is not None:
                        # The callback may revoke the entire test peer. It must
                        # verify denial before this ephemeral profile is removed.
                        active_test(page)
                        return
                    assert page.evaluate("async()=> (await fetch('/api/v1/auth/logout',{method:'POST'})).ok")
                    assert page.evaluate("async()=> (await fetch('/api/v1/auth/me')).status") == 401
                    print('Firefox signed out and session refused PASS', flush=True)
                finally:
                    ctx.close()

def verify_handover(page, switch_path, revoke):
    """Keep the original document and login across a forced path change."""
    page.evaluate("window.dveHandoverDocument = true")
    logins = []
    def observe(request):
        if request.url.endswith('/api/v1/auth/login'):
            logins.append(True)
    page.on('request', observe)
    try:
        switch_path()
        page.wait_for_function("""async () => {
          try {
            const response = await fetch('/api/v1/cluster/resources',
              {cache:'no-store',signal:AbortSignal.timeout(4000)});
            return response.ok && !!(await response.json());
          } catch { return false; }
        }""", timeout=20000, polling=500)
        assert page.evaluate("window.dveHandoverDocument===true")
        assert not logins and not page.locator('#login-overlay').is_visible()
        assert page.evaluate("async()=> (await fetch('/api/v1/auth/me',{cache:'no-store'})).ok")
        print('Firefox original authenticated document survived path change PASS', flush=True)
        revoke()
        result = page.evaluate("""async () => {
          try {
            const r = await fetch('/api/v1/cluster/resources',
              {cache:'no-store',signal:AbortSignal.timeout(10000)});
            return r.status;
          } catch(e) { return e.name; }
        }""")
        if result not in ('TypeError','TimeoutError','AbortError'):
            raise AssertionError('Revoked tunnel still returned HTTP')
        print('Firefox signed-in page lost access after revocation PASS', flush=True)
    finally:
        page.remove_listener('request', observe)
