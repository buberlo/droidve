#!/usr/bin/env python3
"""Exercise the real Android scheduler, controller, worker and Chrome dashboard.

Use a disposable loopback controller with a synthetic stopped Gitea launcher.
Requires adb, requests, Playwright and Chrome. No existing guest is used.
The controller CA is copied over adb for requests. The isolated browser
accepts the test controller certificate on the forwarded loopback port.
"""
import os, subprocess as sp, requests, time, secrets, json, re
from playwright.sync_api import sync_playwright
from pathlib import Path
import argparse, tempfile, hashlib

PACKAGES = Path(__file__).resolve().parents[1] / "core/internal/protocol/packages"

def catalogue(page, film=False):
    expected = {p['id'] for p in json.loads((PACKAGES / 'index.json').read_text())}
    expected.update(['debian-shell', 'alpine', 'ubuntu', 'gitea', 'llama-cpp', 'droidx'])
    limited = {'pihole', 'adguardhome', 'wireguard', 'filebrowser', 'home-assistant', 'droidx'}
    page.locator('[data-select=store]:visible').first.click()
    page.wait_for_selector('#store-matches')
    cards = page.locator('.store-card')
    ids = cards.evaluate_all("cards => cards.map(c=>c.dataset.app || (c.querySelector('#wg-access')?'wireguard':''))")
    assert set(ids) == expected | {'wireguard'} and len(ids) == 27, ids
    for card, name in zip(cards.all(), ids):
        report = card.locator('.astra-report')
        assert report.get_attribute('data-result') == ('Limited' if name in limited else 'Passed'), name
        card.locator('summary').click()
        assert report.locator('p').is_visible() and len(report.locator('p').inner_text()) > 25
        card.locator('summary').click()
    print('All 27 development reports opened and matched expected status', flush=True)
    if film:
        page.locator('#filter-apps').scroll_into_view_if_needed()
        page.wait_for_timeout(1200)
        page.select_option('#store-result', 'Limited')
        page.wait_for_timeout(1400)
        page.locator('#filter-apps').press_sequentially('Pi-hole', delay=135)
        page.locator('.store-card:visible summary').click()
        assert 'Port 53' in page.inner_text('.store-card:visible .astra-report p')
        page.wait_for_timeout(2200)
        page.fill('#filter-apps', '')
        page.select_option('#store-result', 'Passed')
        page.locator('#filter-apps').press_sequentially('Gitea', delay=150)
        page.locator('.store-card:visible summary').click()
        assert 'Git push' in page.inner_text('.store-card:visible .astra-report p')
        page.wait_for_timeout(2400)
        return
    for width in [1420, 960, 390]:
        page.set_viewport_size(dict(width=width, height=850))
        for result, count in [('Passed',21),('Limited',6),('Failed',0),('Untested',0),('',27)]:
            page.select_option('#store-result', result)
            assert page.locator('.store-card:visible').count() == count, (width,result)
            text = page.inner_text('#store-matches')
            assert text == (f'Showing {count} of 27 entries' if count else 'No matching apps. Change the search or test filter.')
        page.select_option('#store-result','Limited')
        page.fill('#filter-apps','PiHole')
        assert page.locator('.store-card:visible').get_attribute('data-app') == 'pihole'
        page.locator('.store-card:visible summary').click()
        page.wait_for_timeout(1200)
        page.fill('#filter-apps','')
        page.select_option('#store-result','')
        overflow = page.locator('.store-card, #main-content').evaluate_all(
            "els=>els.filter(e=>e.scrollWidth>e.clientWidth+1).map(e=>[e.dataset.app||e.id,e.clientWidth,e.scrollWidth])")
        assert not overflow, (width, overflow)
        print('Search, test filters and layout passed', width, flush=True)
    page.set_viewport_size(dict(width=1420,height=900))
    page.fill('#filter-apps','Gitea')
    page.wait_for_timeout(1800)


def approval_once(page, session, base, origin, sh, restart_worker):
    node = session.get(base + '/cluster/resources', timeout=5).json()['nodes'][0]['id']
    url = f'{base}/nodes/{node}/instances/vm-lab/recovery'
    script = 'agent/instances/vm-lab/rootfs/opt/gitea/start-gitea.sh'
    prior = sh('sha256sum ' + script).split()[0]
    def open_updates():
        page.locator('[data-guest=vm-lab]').first.click()
        page.click('[data-maintain=vm-lab]')
        page.wait_for_selector('dialog[open] [data-rollback],dialog[open] [data-apply]')
    open_updates()
    button = page.locator('dialog[open] [data-apply]')
    assert 'Approve once' in button.inner_text()
    page.once('dialog', lambda msg: msg.dismiss())
    button.click()
    assert sh('sha256sum ' + script).split()[0] == prior
    page.wait_for_timeout(1400)
    page.once('dialog', lambda msg: msg.accept())
    with page.expect_response(lambda r:r.url == url and r.request.post_data_json.get('action')=='apply') as update:
        button.click()
    request = update.value.request.post_data_json
    assert request['once'] and request['approval'] and not update.value.json()['RestoreAt']
    warning = page.get_by_text('Launcher updated without a verified recovery point.', exact=False)
    warning.wait_for()
    assert sh('sha256sum ' + script).split()[0] == hashlib.sha256((PACKAGES / 'gitea.sh').read_bytes()).hexdigest()
    print('Cancel left original bytes intact. One-time approval installed the bundled launcher.',flush=True)
    page.wait_for_timeout(1700)
    page.click('dialog[open] [data-close]')
    restart_worker()
    page.goto(origin+'/')
    page.wait_for_timeout(4000)
    open_updates()
    warning.wait_for()
    assert not page.locator('[data-recover-update]').count()
    print('Rollback limitation persisted after worker restart',flush=True)
    page.once('dialog',lambda msg: msg.accept())
    page.click('dialog[open] [data-rollback]')
    page.get_by_text('Launcher rolled back.',exact=False).wait_for()
    replay = session.post(url, headers={'Origin': origin}, json=request, timeout=15)
    assert not replay.ok and 'approval expired or used' in replay.text
    assert sh('sha256sum ' + script).split()[0] == prior
    page.click('dialog[open] [data-close]')
    open_updates()
    assert 'Approve once' in button.inner_text()
    print('Original bytes restored. Replayed approval refused. Fresh approval required.',flush=True)
    page.wait_for_timeout(1800)


def dashboard_sync(page, browser, origin, password):
    tablet=browser.new_context(ignore_https_errors=True, viewport={'width':850,'height':1050})
    assert tablet.request.post(origin+'/api/v1/auth/login', headers={'Origin':origin},
                               data={'username':'admin','password':password}).ok
    other=tablet.new_page()
    other.set_default_timeout(12000)
    other.goto(origin+'/')
    other.wait_for_selector('[data-widget=applications]')
    def edit(tab,op):
        tab.click(f'[data-edit="{op}"]')
    def save(tab):
        with tab.expect_response(lambda r:r.url.endswith('/dashboard') and r.request.method=='PUT' and r.status!=409) as saved:
            edit(tab,'save')
        assert saved.value.ok
        tab.wait_for_selector('[data-edit=edit]')
    def current():
        return tablet.request.get(origin+'/api/v1/dashboard').json()
    try:
        edit(page,'edit')
        edit(page,'add-tasks')
        page.click('[data-widget=tasks] [data-edit=up]')
        page.click('[data-widget=tasks] [data-edit=width]')
        page.click('[data-pin$=":vm-lab"]')
        page.wait_for_selector('[data-pin][aria-pressed=true]')
        assert page.is_visible('[data-edit=save]') and page.is_visible('[data-widget=tasks]')
        assert not any(w['id']=='tasks' for w in current()['widgets'])
        assert len(current()['favorites'])==1
        print('Favorite saved without publishing or discarding draft',flush=True)
        page.wait_for_timeout(1400)
        edit(other,'edit')
        edit(other,'add-backups')
        save(other)
        assert len(current()['favorites'])==1
        page.once('dialog',lambda msg: msg.dismiss())
        edit(page,'save')
        page.wait_for_timeout(800)
        assert page.is_visible('[data-edit=save]') and page.is_visible('[data-widget=tasks]')
        assert any(w['id']=='backups' for w in current()['widgets'])
        print('Other browser saved independently. Declining replacement preserved both layouts.',flush=True)
        page.once('dialog',lambda msg: msg.accept())
        save(page)
        expected=current()
        assert expected['widgets'][-2]==dict(id='tasks',wide=False)
        assert len(expected['favorites'])==1 and not any(w['id']=='backups' for w in expected['widgets'])
        other.wait_for_selector('[data-widget=tasks]')
        assert not other.locator('[data-widget=backups]').count()
        page.reload()
        page.wait_for_selector('[data-widget=tasks]')
        for tab in (other,page):
            assert tab.locator('[data-widget]').evaluate_all('els=>els.map(e=>e.dataset.widget)')==[w['id'] for w in expected['widgets']]
            assert tab.locator('[data-pin][aria-pressed=true]').count()==1
            assert tab.locator('#main-content').evaluate('el=>el.scrollWidth<=el.clientWidth+1')
        print('Explicit replacement, automatic sync, order, width, favorite and reload passed',flush=True)
        page.wait_for_timeout(2000)
    finally:
        tablet.close()


def seed_photo_layers(sh, directory):
    """Reuse only content-addressed package bytes, never instance data."""
    if not re.fullmatch(r'/data/local/tmp/dve-layers[.][a-zA-Z0-9]{8}',directory):
        raise ValueError('Unexpected rehearsal cache path')
    sh('mkdir -p agent/cache/layers')
    used = count = 0
    for name in sh(f'test ! -L {directory} && ls {directory}').splitlines():
        if not re.fullmatch(r'[a-f0-9]{64}[.]blob',name):
            continue
        src = directory+'/'+name
        size = int(sh(f'test -f {src} && test ! -L {src} && stat -c %s {src}'))
        if not 0 < size <= (512 << 20)-used:
            continue
        dst = 'agent/cache/layers/'+name
        if sh(f'cp {src} {dst} && sha256sum {dst}').split()[0] != name[:-5]:
            raise RuntimeError('Invalid registry layer in test cache')
        used += size
        count += 1
    print('Verified rehearsal cache',count,'layers,',used,'bytes',flush=True)
    return count,used


def photo_connections(sh,stack):
    """Read only counts from the two isolated services. Never export tokens."""
    import shlex
    def run(kind,command):
        guest=stack[kind]
        if not re.fullmatch(r'vm-[a-f0-9]+',guest['id']):
            raise ValueError('Unexpected database ID')
        port=int(guest['ports'][0]['guest'])
        if not 1024<=port<=65535:
            raise ValueError('Unexpected database port')
        root='agent/instances/'+guest['id']+'/rootfs'
        script=f'export PATH=/usr/bin:/bin PORT={port}; '+command
        return sh(f'./droidve-runtime --root "$PWD/{root}" --fakeroot 0 --cwd /var/lib/{kind} -- /bin/sh -c '+shlex.quote(script))
    pg=run('postgresql',"""export PGPASSWORD=$(cat .initial) PGCONNECT_TIMEOUT=3
exec /usr/lib/postgresql/17/bin/psql -X -At -h 127.0.0.1 -p "$PORT" -U postgres -d immich \
-c "select count(*) from pg_stat_activity where datname=current_database() and pid<>pg_backend_pid() and backend_type='client backend'" \
-c "show max_connections" \
-c "select count(*) from pg_extension where extname='vector'" \
-c "select count(*) from information_schema.tables where table_schema='public' and table_type='BASE TABLE'" """)
    redis=run('redis',"""export REDISCLI_AUTH=$(cat .initial)
redis-cli -h 127.0.0.1 -p "$PORT" --raw INFO clients | grep '^connected_clients:'""")
    if not re.fullmatch(r'\d+\s+\d+\s+1\s+\d+',pg) or not re.fullmatch(r'connected_clients:\d+',redis):
        raise RuntimeError('Database connection probes unavailable')
    clients,capacity,_,tables=map(int,pg.split())
    assert clients < capacity-1, "PostgreSQL maintenance capacity exhausted"
    cache=int(redis.split(':')[1])-1
    print('PostgreSQL clients',clients,'of',capacity,'public tables',tables,'Redis clients',cache,flush=True)
    return clients,tables,cache


def photo_install(page,session,base,origin,adb,sh):
    def node():
        return session.get(base+'/cluster/resources',timeout=6).json()['nodes'][0]
    endpoint=base+'/nodes/'+node()['id']+'/instances/'
    page.locator('[data-select=store]:visible').first.click()
    page.click('[data-install=immich]')
    assert page.is_checked('#photo-auto')
    page.wait_for_timeout(1200)
    try:
        with page.expect_response(lambda r:r.url.endswith('/instances') and r.request.method=='POST',timeout=3600000) as pending:
            page.click('#form-create-guest [type=submit]')
            page.wait_for_selector('#cg-progress .install-progress',timeout=45000)
            assert page.is_disabled('#cg-appliance')
            page.wait_for_timeout(1400)
            page.get_by_role('button',name='Run in background',exact=True).click()
            page.wait_for_selector('#service-editor',state='hidden')
            page.locator('[data-select=datacenter]:visible').first.click()
        response=pending.value
        data=response.json()
        assert response.ok and not data.get('start_error'),str(data.get('error') or data.get('start_error'))[:350]
        assert data['status']=='RUNNING'
        port=adb('forward','tcp:0','tcp:'+str(data['ports'][0]['guest']))
        try:
            for _ in range(120):
                try:
                    r=requests.get('http://127.0.0.1:'+port+'/api/server/ping',timeout=3)
                    if r.ok and r.json().get('res')=='pong':
                        break
                except requests.RequestException:
                    pass
                page.wait_for_timeout(1500)
            else:
                raise RuntimeError('Immich ping timed out')
            print('Immich API pong',flush=True)
            stack={g['appliance']:g for g in node()['instances'] if g.get('appliance') in ('postgresql','redis','immich')}
            assert len(stack)==3 and all(g['status']=='RUNNING' for g in stack.values())
            assert stack['immich']['postgres_id']==stack['postgresql']['id']
            assert stack['immich']['redis_id']==stack['redis']['id']
            for kind,g in stack.items():
                assert re.fullmatch(r'vm-[a-f0-9]+',g['id'])
                cfg=json.loads(sh('cat agent/instances/'+g['id']+'/config.json'))
                assert not any(key in cfg.get('env',{}) for key in ('DVE_INITIAL_PASSWORD','DVE_REDIS_PASSWORD'))
                if kind=='postgresql':
                    assert sh('test -f agent/instances/'+g['id']+'/rootfs/var/lib/postgresql/.photo-db && echo ready')=='ready'
            assert min(photo_connections(sh,stack))>0, 'Missing Immich schema or service connections'
            uid=stack['immich']['id']
            dashboard=page.locator(f'[data-widget=applications] tr:has([data-id="{uid}"])')
            dashboard.get_by_text('Immich API responding',exact=False).first.wait_for(timeout=30000)
            assert 'Stale' not in dashboard.inner_text()
            print('Background completion preserved dashboard with a fresh Immich API result',flush=True)
            page.wait_for_timeout(2200)
            dashboard.locator('button.resource').first.click()
            page.wait_for_selector('[data-dependencies]')
            assert page.locator('[data-related-guest]').count()==2
            assert 'Update check failed' not in page.inner_text('#main-content')
            for kind in ('postgresql','redis'):
                key=stack[kind]['id']
                page.click(f'[data-related-guest="{key}"]')
                page.wait_for_selector(f'[data-related-guest="{uid}"]')
                page.wait_for_timeout(1300)
                page.click(f'[data-related-guest="{uid}"]')
                page.wait_for_selector(f'[data-related-guest="{key}"]')
            print('Both database links and reverse links verified. No update failure notice.',flush=True)
            print('All three guests running, PostgreSQL bootstrap complete, credentials excluded from config',flush=True)
            page.wait_for_timeout(2500)
        finally:
            adb('forward','--remove','tcp:'+port)
    finally:
        page.wait_for_timeout(2600)
        for kind in ('immich','redis','postgresql'):
            for guest in node()['instances']:
                if guest.get('appliance')==kind and guest['status']=='RUNNING':
                    session.post(endpoint+guest['id']+'/stop',headers={'Origin':origin},json={},timeout=45).raise_for_status()


def install_preview(page):
    posts=[]
    page.on('request',lambda r:posts.append(r.method) if r.url.endswith('/instances') and r.method=='POST' else None)
    def open_store(name):
        page.locator('[data-select=store]:visible').first.click()
        page.click(f'[data-install="{name}"]')
        page.wait_for_selector('#cg-plan')
    open_store('immich')
    required=1024+412686727*4//(1<<20)
    assert page.is_checked('#photo-auto') and page.is_hidden('#photo-deps') and page.is_disabled('#fb-password')
    assert page.is_checked('#cg-start') and page.is_disabled('#cg-start')
    assert page.input_value('#cg-mem')=='1024'
    assert 'RAM target 2048 MiB including 1024 MiB for databases' in page.inner_text('#cg-plan')
    page.fill('#cg-mem','65536')
    assert 'exceeds available RAM' in page.inner_text('#cg-error')
    page.wait_for_timeout(1100)
    page.fill('#cg-mem','1024')
    assert f'{required+2048} MiB' in page.inner_text('#cg-plan'),page.inner_text('#cg-plan')
    page.wait_for_timeout(1800)
    page.uncheck('#photo-auto')
    assert page.is_visible('#photo-deps') and page.is_enabled('#fb-password') and page.is_enabled('#cg-start')
    text=page.inner_text('#cg-plan')
    assert 'RAM target 1024 MiB' in text and 'for databases' not in text
    assert f'{required} MiB' in text and 'Image download' in text and '13230' in text,text
    assert page.is_hidden('#cg-error')
    print('Immich estimate, free space and port visible on Astra',flush=True)
    page.wait_for_timeout(1700)
    page.select_option('#cg-appliance','pihole')
    assert 'DNS 15380 TCP/UDP' in page.inner_text('#cg-plan')
    page.fill('#dns-port','15380')
    assert 'different' in page.inner_text('#cg-error')
    page.fill('#dns-port','15381')
    assert page.is_hidden('#cg-error')
    page.wait_for_timeout(1400)
    page.click('#service-editor .modal-close')
    def limit(route):
        response=route.fetch()
        info=response.json()
        info['nodes'][0]['disk_free_mb']=1600
        info['nodes'][0]['instances'][0]['ports']=[dict(guest=15380,name='existing')]
        route.fulfill(response=response,json=info)
    page.route('**/api/v1/cluster/resources',limit)
    page.reload()
    page.wait_for_selector('[data-widget=applications] [data-id=vm-lab]')
    open_store('code-server')
    assert '2048 MiB' in page.inner_text('#cg-plan')
    assert '448 MiB' in page.inner_text('#cg-error')
    page.wait_for_timeout(1500)
    page.select_option('#cg-appliance','pihole')
    assert '15380 is already assigned' in page.inner_text('#cg-error')
    page.click('#service-options summary')
    page.fill('#cg-guest-port','13231')
    assert page.is_hidden('#cg-error') and 'DNS 15382' in page.inner_text('#cg-plan')
    assert not posts
    print('Simulated low disk and reserved DNS port detected. Correction cleared warning, no create request.',flush=True)
    page.wait_for_timeout(1300)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('recordings', type=Path)
    parser.add_argument('--policy', action='store_true', help='Compare automatic Gitea and manual Nextcloud on one scheduler tick')
    parser.add_argument('--read-only', action='store_true', help='Exercise automatic policy with an unwritable Gitea backup directory')
    parser.add_argument('--broken-launcher', nargs=2, type=Path, metavar=('RUNTIME_DIR','GITEA_ARCHIVE'),
                        help='Use a disposable CLI built with the exit-42 launcher fixture and real Gitea')
    parser.add_argument('--catalogue', action='store_true', help='Verify every bundled store report and responsive filters')
    parser.add_argument('--store-tour', action='store_true', help='Record full-width search and development reports')
    parser.add_argument('--once', action='store_true', help='Exercise approval, worker restart, rollback and replay rejection')
    parser.add_argument('--dashboard', action='store_true', help='Check concurrent widget and favorite edits from two Chrome contexts')
    parser.add_argument('--preview', action='store_true', help='Verify app install estimates and simulated disk and port conflicts')
    parser.add_argument('--photos',nargs=2,type=Path,metavar=('RUNTIME_DIR','DEBIAN_ARCHIVE'),help='Provision real isolated Immich services and verify the API')
    parser.add_argument('--photo-cache',help='Optional on-device directory containing verified rehearsal layers')
    args = parser.parse_args()
    if args.photo_cache and not args.photos:
        parser.error('--photo-cache requires --photos')
    args.catalogue = args.catalogue or args.store_tour
    args.policy = args.policy or args.read_only
    if sum(map(bool, (args.policy, args.broken_launcher, args.catalogue, args.once, args.dashboard, args.preview, args.photos))) > 1:
        parser.error('Choose a single rehearsal')
    if not __debug__ or not os.environ.get('ANDROID_SERIAL'):
        parser.error('Use normal Python with ANDROID_SERIAL set to a test device')
    if not args.binary.is_file() or not args.recordings.is_dir():
        parser.error('Provide an ARM64 CLI and an existing recording directory')
    with tempfile.TemporaryDirectory() as work:
        run(args, Path(work) / 'ca.crt')

def rollback(page, session, base, origin, sh, owner, tmp, restart_worker):
    from check_gitea_upgrade import service
    def guests():
        return session.get(base+'/cluster/resources', timeout=5).json()['nodes'][0]
    endpoint = base+'/nodes/'+guests()['id']+'/instances/'
    def call(path, **body):
        r = session.post(path, headers={'Origin':origin}, json=body, timeout=100)
        r.raise_for_status()
        return r.json()
    def rpc(action, **opts):
        return call(endpoint+'vm-lab/recovery', action=action, **opts)
    def wait(guest, status):
        for _ in range(35):
            g = next((g for g in guests()['instances'] if g['id']==guest), {})
            if g.get('status')==status:
                return g
            page.wait_for_timeout(1000)
        raise AssertionError('Expected '+status+', got '+str(g.get('status')))
    call(endpoint+'vm-lab/start')
    try:
        commit = service('baseline', '32943', tmp, owner, None)
    finally:
        call(endpoint+'vm-lab/stop')
    wait('vm-lab','STOPPED')
    kit = call(base+'/recovery-kit')
    rpc('init',password=secrets.token_urlsafe(27),recipient=kit['public'],keep=2)
    page.locator('[data-guest=vm-lab]').first.click()
    page.click('[data-maintain=vm-lab]')
    page.click('dialog[open] [data-apply]')
    page.wait_for_selector('dialog[open] [data-recover-update]',timeout=90000)
    before = rpc('check')['RestoreAt']
    page.click('dialog[open] [data-close]')
    call(endpoint+'vm-lab/start')
    failed = wait('vm-lab','FAILED')
    assert failed['exit_code']==42
    assert failed['update_notice']=='Service failed · Review recovery'
    marker = '/rootfs/var/lib/gitea/data/fixture-migration'
    assert sh('cat agent/instances/vm-lab'+marker)=='incompatible'
    print('Faulty launcher exited 42 after writing migration marker',flush=True)
    page.wait_for_timeout(3000)
    copy = rpc('restore',kit=True,password=kit['secret'],at=before,name='gitea-recovered',port=32944)
    restored = wait(copy['id'],'STOPPED')
    assert not restored.get('auto_start') and not restored.get('auto_update')
    assert sh('test ! -e agent/instances/'+copy['id']+marker+' && echo clean')=='clean'
    assert sh('cat agent/instances/vm-lab'+marker)=='incompatible'
    call(endpoint+copy['id']+'/start')
    try:
        service('restored','32944',tmp,owner,commit)
        page.wait_for_timeout(3500)
    finally:
        call(endpoint+copy['id']+'/stop')
    wait(copy['id'],'STOPPED')
    rpc('settings',auto=True)
    page.click('[data-maintain=vm-lab]')
    page.wait_for_selector('dialog[open] [data-rollback]')
    assert page.is_checked('dialog[open] [data-auto]')
    assert page.locator('[data-failure-recovery]').is_visible()
    assert page.locator('[data-recover-update]').is_visible()
    assert not page.locator('[data-binary-patch]').count()
    page.wait_for_timeout(2400)
    page.once('dialog',lambda msg: msg.accept())
    page.click('dialog[open] [data-rollback]')
    page.get_by_text('Launcher rolled back.',exact=False).wait_for()
    assert not page.is_checked('dialog[open] [data-auto]')
    assert not page.locator('dialog[open] [data-rollback]').count()
    assert page.locator('dialog[open] [data-recover-update]').is_visible()
    assert sh('sha256sum agent/instances/vm-lab/rootfs/opt/gitea/start-gitea.sh').split()[0] == hashlib.sha256((PACKAGES/'gitea.sh').read_bytes()).hexdigest()
    assert not json.loads(sh('cat agent/instances/vm-lab/config.json')).get('auto_update')
    assert sh('cat agent/instances/vm-lab'+marker)=='incompatible'
    print('Failed source launcher rolled back with automatic updates disabled. Migrated data left intact.',flush=True)
    page.wait_for_timeout(1700)
    print('Independent recovery retained the private repository and excluded failed migration',flush=True)
    page.click('dialog[open] [data-close]')
    restart_worker()
    page.goto(origin+'/')
    # A restored copy has no independent repository yet. Its upgrade must
    # remain paused. The original still has its working repository.
    expected = {'vm-lab': 'Launcher update available', copy['id']: 'Launcher update paused'}
    deadline = time.monotonic()+105
    while time.monotonic()<deadline:
        node = guests()
        entries = {g['id']:g for g in node.get('instances') or []}
        if node['online'] and all(entries.get(i,{}).get('update_notice') == notice for i,notice in expected.items()):
            break
        page.wait_for_timeout(1500)
    else:
        raise AssertionError('No fresh scheduler result for both guests')
    assert not call(endpoint+copy['id']+'/recovery',action='status')['configured']
    assert rpc('status')['configured']
    status = rpc('check')
    assert not status['Rollback'] and status['RestoreAt']==before
    duplicate = session.post(endpoint+'vm-lab/recovery', headers={'Origin': origin}, json={'action':'rollback'}, timeout=20)
    assert not duplicate.ok and 'no previous launcher' in duplicate.text
    print('Duplicate rollback rejected after restart, original recovery point retained',flush=True)
    for guest_id in ('vm-lab',copy['id']):
        assert entries[guest_id]['status']=='STOPPED' and not entries[guest_id].get('auto_update')
        path = 'agent/instances/'+guest_id+'/rootfs/opt/gitea/start-gitea.sh'
        assert sh('sha256sum '+path).split()[0] == hashlib.sha256((PACKAGES/'gitea.sh').read_bytes()).hexdigest()
    print('Both launchers unchanged after worker restart and next scheduler tick',flush=True)
    page.wait_for_timeout(4200)


def compare_policy(page, session, base, origin, sh, read_only):
    """Check policy and actual launcher bytes, not just the dashboard label."""
    node = session.get(base + '/cluster/resources', timeout=5).json()['nodes'][0]['id']
    def post(path, **body):
        response = session.post(base + path, json=body, headers={'Origin': origin}, timeout=20)
        response.raise_for_status()
        return response.json()

    def rpc(guest, action, **opts):
        return post(f'/nodes/{node}/instances/{guest}/recovery', action=action, **opts)

    kit = post('/recovery-kit')
    for guest in ('vm-lab', 'vm-cloud'):
        rpc(guest, 'init', password=secrets.token_urlsafe(27), recipient=kit['public'], keep=2)
    if read_only:
        sh('chmod 500 agent/recovery/vm-lab')
    page.locator('[data-guest=vm-lab]').first.click()
    page.click('[data-maintain=vm-lab]')
    page.wait_for_selector('dialog[open] [data-apply]')
    assert not page.is_checked('dialog[open] [data-auto]')
    page.check('dialog[open] [data-auto]')
    with page.expect_response(lambda r: r.url.endswith('/vm-lab/recovery') and r.request.post_data_json.get('action')=='settings') as saved:
        page.click('dialog[open] [data-save]')
    assert saved.value.json()['Auto']
    page.click('dialog[open] [data-close]')
    page.goto(origin + '/')
    print('Automatic launcher updates enabled for Gitea only', flush=True)
    alert = page.locator('[data-widget=alerts] [data-maintain=vm-cloud]')
    alert.wait_for(timeout=90000)
    assert 'Launcher update available' in alert.inner_text()
    if read_only:
        pause = page.locator('[data-widget=alerts] [data-maintain=vm-lab]')
        page.get_by_text('Gitea Lab · Launcher update paused', exact=True).wait_for(timeout=20000)
        assert sh('cat agent/instances/vm-lab/rootfs/opt/gitea/start-gitea.sh') == 'exit 1'
        assert not rpc('vm-lab', 'status')['points']
        pause.click()
        page.get_by_text('Update paused. The recovery point could not be saved.', exact=False).wait_for()
        assert page.is_checked('dialog[open] [data-auto]')
        print('Read-only repository paused automatic installation and retained the reason', flush=True)
        page.wait_for_timeout(1600)
        sh('chmod 700 agent/recovery/vm-lab')
        page.click('dialog[open] [data-retry]')
        page.wait_for_selector('dialog[open] [data-recover-update]')
        page.click('dialog[open] [data-close]')
        pause.wait_for(state='detached', timeout=20000)
    expected = hashlib.sha256((PACKAGES / 'gitea.sh').read_bytes()).hexdigest()
    for _ in range(40):
        if sh('sha256sum agent/instances/vm-lab/rootfs/opt/gitea/start-gitea.sh').split()[0] == expected:
            break
        page.wait_for_timeout(500)
    else:
        raise AssertionError('Automatic launcher did not match bundled Gitea')
    assert sh('cat agent/instances/vm-cloud/rootfs/opt/droidve-launch') == 'exit 1'
    assert not rpc('vm-cloud', 'status')['points']
    manual = rpc('vm-cloud', 'check')
    assert manual['Available'] and not manual['Auto'] and not manual['Rollback']
    auto = rpc('vm-lab', 'check')
    assert auto['Auto'] and auto['Rollback'] and not auto['Available']
    assert len(rpc('vm-lab', 'status')['points']) == 1
    rpc('vm-lab', 'verify', kit=True, password=kit['secret'], at=auto['RestoreAt'])
    print('Gitea script hash and encrypted trial restore passed. Nextcloud unchanged.', flush=True)
    alert.click()
    page.wait_for_selector('dialog[open] [data-apply]')
    assert not page.is_checked('dialog[open] [data-auto]')
    page.wait_for_timeout(2000)
    page.click('dialog[open] [data-close]')
    page.wait_for_timeout(1500)


def run(args, cert):

    def adb(*args, **kw):
        return sp.check_output(['adb', *args], timeout=45, **kw).decode().strip()
    d = adb('shell', 'mktemp -d /data/local/tmp/dve-live.XXXXXXXX')
    if not re.fullmatch('/data/local/tmp/dve-live[.][a-zA-Z0-9]{8}', d):
        raise RuntimeError('Unexpected fixture path')

    def sh(script):
        return adb('shell', '-T', 'sh', input=('cd ' + d + ' || exit 1\n' + script + '\n').encode())
    port = None
    pw = secrets.token_urlsafe(27)

    def start(env, cmd, name):
        script = 'cd ' + d + ' || exit 1\nexport ' + env + '\n./dve ' + cmd + ' >' + name + '.log 2>&1 &\necho $! > ' + name + '.pid\nwait\n'
        proc = sp.Popen(['adb', 'shell', '-T', 'sh'], stdin=sp.PIPE, stdout=sp.DEVNULL)
        proc.stdin.write(script.encode())
        proc.stdin.close()
        return proc
    try:
        adb('push', str(args.binary), d + '/dve')
        guest = 'agent/instances/vm-lab'
        spec = dict(id='vm-lab', name='Gitea Lab', adapter='linux-pocketlinux', appliance='gitea', command=['/opt/gitea/start-gitea.sh'])
        sh(f"chmod 700 dve; mkdir -p {guest}/rootfs/opt/gitea {guest}/data; echo '{json.dumps(spec)}' > {guest}/config.json; echo 'exit 1' >{guest}/rootfs/opt/gitea/start-gitea.sh")
        if args.once:
            sh(f"printf '#!/bin/sh\\necho prior launcher\\n' > {guest}/rootfs/opt/gitea/start-gitea.sh")
        extra = ''
        if args.photos:
            runtime, archive = args.photos
            if args.photo_cache:
                seed_photo_layers(sh,args.photo_cache)
            sh('mkdir -p ctrl/appliances')
            for name in ('droidve-runtime','droidve-extract'):
                adb('push',str(runtime/name),d+'/'+name)
            adb('push',str(archive),d+'/ctrl/appliances/debian13-minimal-arm64.tar.gz')
            sh('chmod 700 droidve-*')
            extra = f' --runtime-bin {d}/droidve-runtime --extract-bin {d}/droidve-extract'
        if args.broken_launcher:
            from check_gitea_upgrade import verify_digest
            runtime, archive = args.broken_launcher
            verify_digest(archive, 'f11e73f4f871d16c60819c1b0fe2f56fa99e3d9d9714d7019b5d3b1ee966edd3')
            for name in ('droidve-runtime','droidve-extract'):
                adb('push', str(runtime / name), d+'/'+name)
            adb('push', str(archive), d+'/base.tar.gz')
            sh(f'set -e; chmod 700 droidve-*; mkdir -p {guest}/runtime {guest}/snapshots; ./droidve-extract --extract {d}/base.tar.gz --dest {d}/{guest}/rootfs')
            script = guest + '/rootfs/opt/gitea/start-gitea.sh'
            adb('push', str(PACKAGES / 'gitea.sh'), d+'/'+script)
            spec.update(fakeroot=False, env=dict(GITEA_HTTP_PORT='32943'), ports=[dict(name='http',guest=32943)])
            owner = secrets.token_urlsafe(27)
            sh(f"set -e; chmod 700 {script}; echo '{json.dumps(spec)}' > {guest}/config.json; umask 077; mkdir -p {guest}/rootfs/var/lib/gitea; echo '{owner}' >{guest}/rootfs/var/lib/gitea/.initial")
            extra = f' --runtime-bin {d}/droidve-runtime --extract-bin {d}/droidve-extract'
        if args.policy:
            entries = json.loads((PACKAGES / 'index.json').read_text())
            digest = next(pkg['sha256'] for pkg in entries if pkg['id'] == 'nextcloud')
            cloud = dict(spec, id='vm-cloud', name='Nextcloud Lab', appliance='nextcloud',
                         command=['/opt/droidve-launch'], rootfs_sha256=digest)
            folder = 'agent/instances/vm-cloud'
            sh(f"mkdir -p {folder}/rootfs/opt {folder}/data; echo '{json.dumps(cloud)}' > {folder}/config.json; echo 'exit 1' >{folder}/rootfs/opt/droidve-launch")
        port = adb('forward', 'tcp:0', 'tcp:38481')
        origin = 'https://127.0.0.1:' + port
        base = origin + '/api/v1'
        ctl = start('DROIDVE_ADMIN_PASSWORD=' + pw, 'controller --listen 127.0.0.1:38481 --data-dir ctrl --discovery-port 0 --proxy-port-start 0', 'ctl')
        s = requests.Session()
        s.trust_env = False
        for _ in range(50):
            if sh('test -s ctrl/certs/ca.crt && echo ready || echo waiting') == 'ready':
                break
            time.sleep(0.25)
        adb('pull', d + '/ctrl/certs/ca.crt', str(cert))
        s.verify = str(cert)
        time.sleep(1)
        s.post(base + '/auth/login', json=dict(username='admin', password=pw), timeout=5).raise_for_status()
        ticket = s.post(base + '/cluster/pairing', json={}).json()
        def launch_worker():
            return start('DROIDVE_PAIRING_CODE=' + ticket['code'], 'agent --controller https://127.0.0.1:38481 --ca-fingerprint ' + ticket['fingerprint'] + ' --data-dir agent --node-name Astra --status-addr= --lan-proxy=false --heartbeat-interval 2s' + extra, 'worker')
        agent = launch_worker()
        def restart_worker():
            nonlocal agent
            sh(f'test "$(readlink /proc/$(cat worker.pid)/exe)" = "{d}/dve" && kill "$(cat worker.pid)"')
            agent.wait(timeout=20)
            agent = launch_worker()


        def state():
            nodes = s.get(base + '/cluster/resources', timeout=4).json()['nodes']
            return next((g for n in nodes for g in n.get('instances') or [] if g['id']=='vm-lab'), {})
        for _ in range(20):
            if state().get('id') == 'vm-lab':
                break
            time.sleep(1)
        assert state().get('id') == 'vm-lab', 'guest absent'
        print('Controller and worker online', state().get('status'), flush=True)
        with sync_playwright() as pwright:
            b = pwright.chromium.launch(channel='chrome', headless=True)
            size = dict(width=1420, height=900)
            ctx = b.new_context(ignore_https_errors=True, viewport=size, record_video_dir=str(args.recordings), record_video_size=size)
            ctx.add_cookies([dict(name=c.name, value=c.value, url=origin + '/', secure=True, httpOnly=True) for c in s.cookies])
            page = ctx.new_page()
            page.set_default_timeout(12000)
            try:
                page.goto(origin + '/')
                page.wait_for_selector('[data-widget=applications] [data-id=vm-lab]')
                assert not state().get('update_notice')
                if args.photos:
                    return photo_install(page,s,base,origin,adb,sh)
                if args.preview:
                    return install_preview(page)
                if args.dashboard:
                    return dashboard_sync(page, b, origin, pw)
                if args.once:
                    return approval_once(page, s, base, origin, sh, restart_worker)
                if args.catalogue:
                    return catalogue(page, args.store_tour)
                if args.broken_launcher:
                    rollback(page, s, base, origin, sh, owner, cert.parent, restart_worker)
                    return
                if args.policy:
                    compare_policy(page, s, base, origin, sh, args.read_only)
                    return
                print('Dashboard ready before automatic check', flush=True)
                page.get_by_text('Launcher update paused', exact=True).first.wait_for(timeout=90000)
                assert state()['update_notice'] == 'Launcher update paused'
                print('Scheduled pause delivered through heartbeat', flush=True)
                page.wait_for_timeout(1600)
                alert = page.locator('[data-widget=alerts] [data-maintain]')
                assert alert.inner_text() == 'Gitea Lab · Launcher update paused'
                print('Attention and application list agree', flush=True)
                alert.click()
                page.click('[data-retry]')
                page.get_by_text('Update paused. The backup repository', exact=False).wait_for()
                node = s.get(base + '/cluster/resources', timeout=5).json()['nodes'][0]['id']
                endpoint = base + '/nodes/' + node + '/instances/vm-lab/recovery'

                def rpc(action, **settings):
                    r = s.post(endpoint, json=dict(action=action, **settings), headers={'Origin': origin}, timeout=20)
                    r.raise_for_status()
                    return r.json()
                kit = s.post(base + '/recovery-kit', json={}, headers={'Origin': origin}, timeout=5).json()
                rpc('init', password=secrets.token_urlsafe(27), recipient=kit['public'], keep=2)
                page.click('[data-retry]')
                page.wait_for_selector('[data-recover-update]')
                stamp = rpc('check')['RestoreAt']
                rpc('verify', kit=True, password=kit['secret'], at=stamp)
                print('Backup enabled via API, dashboard retry and trial restore passed', flush=True)
                page.wait_for_selector('[data-rollback]')
                page.wait_for_timeout(1500)
                page.click('dialog[open] [data-close]')
                page.get_by_text('Launcher update paused', exact=True).first.wait_for(state='detached', timeout=20000)
                assert alert.count() == 0 and not state().get('update_notice')
                print('Verified backup applied to disposable launcher and notice cleared', flush=True)
                page.wait_for_timeout(1800)
            finally:
                video = page.video
                ctx.close()
                label = 'Astra per-app updates' if args.policy else 'Astra attention and recovery'
                if args.read_only:
                    label = 'Astra backup write failure'
                if args.broken_launcher:
                    label = 'Astra Gitea failed launcher'
                if args.catalogue:
                    label = "Astra Store tour" if args.store_tour else "Astra Store catalogue"
                if args.once:
                    label = "Astra one-time approval"
                if args.dashboard:
                    label = "Astra dashboard sync"
                if args.preview:
                    label = "Astra installation preview"
                if args.photos:
                    label = "Astra Immich quick setup"
                video.path().rename(args.recordings / (time.strftime('%Y%m%d-%H%M%S') + '-' + label + '.webm'))
                b.close()
    finally:
        for name in ['worker', 'ctl']:
            sh(f'if test -f {name}.pid; then pid=$(cat {name}.pid); if test "$(readlink /proc/$pid/exe)" = "{d}/dve"; then kill "$pid"; fi; fi')
        if port:
            adb('forward', '--remove', 'tcp:' + port)
        time.sleep(1)
        if args.read_only:
            sh('if test -d agent/recovery/vm-lab; then chmod 700 agent/recovery/vm-lab; fi')
        adb('shell', 'rm', '-r', d)
if __name__ == '__main__':
    main()
