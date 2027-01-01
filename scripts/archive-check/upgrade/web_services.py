"""Loopback HTTP via an ADB forward to a disposable guest."""
import hashlib
import random
import socket
import time
import requests


def ready(port):
    base = f'http://127.0.0.1:{port}/'
    with requests.Session() as client:
        client.trust_env = False
        for _ in range(60):
            try:
                if client.get(base, timeout=4, allow_redirects=False).status_code < 500:
                    break
            except requests.RequestException:
                pass
            time.sleep(1)
        else:
            raise TimeoutError('guest HTTP readiness')
    return base


def check(name, port, password, value, write):
    base = ready(port)
    with requests.Session() as client:
        client.trust_env = False
        if name == 'nextcloud':
            state = client.get(base+'status.php',timeout=15).json()
            assert state['installed'] and not state['maintenance']
            url = base+'remote.php/dav/files/admin/droidve.dat'
            auth = ('admin',password)
            content = random.Random(value).randbytes(65536)
            if write:
                assert client.put(url,auth=auth,data=content,timeout=30).status_code == 201
            response = client.get(url,auth=auth,timeout=30)
            assert response.status_code == 200 and response.content == content
            return
        if name == 'node-red':
            if write:
                flows = [
                    dict(id='trial', type='tab', label='DroidVE test'),
                    dict(id='input', type='http in', z='trial', method='get',
                         url='/test-flow', wires=[['change']]),
                    dict(id='change', type='change', z='trial', wires=[['response']],
                         rules=[dict(t='set', p='payload', pt='msg', to=value, tot='str')]),
                    dict(id='response', type='http response', z='trial', wires=[])]
                client.post(base+'flows', json=flows, timeout=15).raise_for_status()
            deadline = time.monotonic()+65
            while time.monotonic() < deadline:
                try:
                    listed = client.get(base+'flows',timeout=10)
                    listed.raise_for_status()
                    if any(node.get('type')=='http in' and node.get('url')=='/test-flow'
                           for node in listed.json()):
                        result = client.get(base+'test-flow', timeout=12)
                        if result.status_code == 200:
                            assert result.text == value, 'unexpected flow payload'
                            return
                        print('Flow HTTP status',result.status_code,flush=True)
                except (requests.Timeout,requests.ConnectionError):
                    print('Waiting for flow response',flush=True)
                time.sleep(2)
            raise AssertionError('flow response mismatch')
        assert name == 'filebrowser'
        api = base+'api/'
        auth = client.post(api+'login', json={'username':'admin','password':password}, timeout=15)
        auth.raise_for_status()
        client.headers['X-Auth'] = auth.text
        size = 100 << 20
        def blocks():
            rng = random.Random(value)
            for _ in range(100):
                yield rng.randbytes(1 << 20)
        if write:
            with socket.create_connection(('127.0.0.1',port), timeout=10) as sock:
                sock.sendall((f'POST /api/resources/proof.bin HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\n'
                              f'X-Auth: {auth.text}\r\nContent-Length: {size}\r\nConnection: close\r\n\r\n').encode())
                sock.sendall(bytes(2 << 20))
            time.sleep(2)
            assert client.get(api+'resources/proof.bin', timeout=10).status_code == 404
            print('Interrupted at 2 MiB, partial file absent', flush=True)
            import tempfile
            with tempfile.TemporaryFile() as body:
                body.writelines(blocks())
                body.seek(0)
                client.post(api+'resources/proof.bin',data=body,timeout=180).raise_for_status()
        expected, actual = hashlib.sha256(), hashlib.sha256()
        for chunk in blocks():
            expected.update(chunk)
        total = 0
        with client.get(api+'raw/proof.bin',stream=True,timeout=180) as result:
            result.raise_for_status()
            for chunk in result.iter_content(1 << 20):
                total += len(chunk)
                actual.update(chunk)
        assert total == size and actual.digest() == expected.digest()
        print('100 MiB verified',actual.hexdigest(),flush=True)


def editor(browser, root, base, password, value, write, phase):
    # Authenticate before starting capture. No browser profile survives this check.
    login = browser.new_context()
    try:
        page = login.new_page()
        page.goto(base)
        field = page.locator('input[type=password]')
        field.fill(password)
        field.press('Enter')
        page.wait_for_url(lambda url: 'login' not in url, timeout=30000)
        state = login.storage_state()
    finally:
        login.close()
    size = dict(width=1600, height=900)
    context = browser.new_context(storage_state=state, viewport=size,
                                  record_video_dir=str(root), record_video_size=size)
    page = context.new_page()
    page.set_default_timeout(30000)
    try:
        page.goto(base+'?folder=/srv/files', wait_until='domcontentloaded')
        page.wait_for_selector('.monaco-workbench')
        page.wait_for_timeout(5500)
        trust = page.get_by_text('Yes, I trust the authors', exact=False)
        if trust.count():
            trust.first.click()
        folders = page.locator('.explorer-folders-view').first
        lines = page.locator('.editor-instance .monaco-editor .view-lines').first
        text = 'DroidVE on Astra '+value[:12]
        if write:
            folders.hover()
            page.locator('.codicon-new-file').first.click()
            page.keyboard.type('proof.txt', delay=65)
            page.keyboard.press('Enter')
            page.wait_for_timeout(1800)
            lines.click(force=True)
            page.keyboard.type(text, delay=55)
            page.keyboard.press('Meta+s')
            page.wait_for_timeout(1800)
            page.reload(wait_until='domcontentloaded')
            page.wait_for_selector('.monaco-workbench')
        folders.get_by_text('proof.txt', exact=True).first.dblclick()
        for _ in range(25):
            if lines.inner_text().replace(chr(160),' ').strip() == text:
                break
            page.wait_for_timeout(500)
        else:
            raise AssertionError('saved file mismatch')
        page.wait_for_timeout(1600)
    finally:
        clip = page.video
        context.close()
        clip.path().rename(root/(time.strftime('%Y%m%d-%H%M%S')+'-Editor '+phase+'.webm'))
