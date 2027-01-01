"""Synchronize the packaged WebView on a private Astra display with Mac Chrome."""
import base64
import json
import hashlib
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import time

from playwright.sync_api import sync_playwright


def run(test, version, apk_sha):
    assert re.fullmatch('[a-f0-9]{64}',apk_sha)
    expected=set("""debian-shell ubuntu alpine postgresql redis gitea code-server mosquitto
        node-red home-assistant adguardhome pihole wireguard nextcloud syncthing filebrowser
        photoprism immich jellyfin navidrome audiobookshelf llama-cpp open-webui vaultwarden
        uptime-kuma grafana droidx""".split())
    limited={'pihole','adguardhome','wireguard','filebrowser','home-assistant','droidx'}
    matched=False
    if not __debug__ or not os.environ.get('ANDROID_SERIAL') or test != 'de.droidve.rehearsaltest':
        raise RuntimeError('Select the disposable rehearsal')
    root=Path(os.environ['DROIDVE_DASHBOARD_RECORDINGS'])
    assert all((root/folder).is_dir() for folder in ('Astra','Mac'))
    stamp=time.strftime('%Y%m%d-%H%M%S')+'-Shared dashboard'
    target=root/'Astra'/(stamp+'.mp4')
    port=None
    errors=[]
    complete=False
    received=bytearray()
    with sync_playwright() as pw:
        browser=pw.chromium.launch(channel='chrome',headless=True)
        device=sp.Popen(['adb','shell','am','instrument','-w','-e','phase','dashboard',
                         test+'/de.droidve.app.Upgrade'],stdout=sp.PIPE,text=True)
        try:
            for line in device.stdout:
                if 'INSTRUMENTATION_STATUS: dashboardReady=' in line:
                    remote,password=line.split('dashboardReady=',1)[1].split()
                    assert port is None and remote.isdecimal()
                    port=sp.check_output(['adb','forward','tcp:0','tcp:'+remote],text=True).strip()
                    origin='https://127.0.0.1:'+port
                    size=dict(width=1420,height=900)
                    ctx=browser.new_context(ignore_https_errors=True,viewport=size,
                        record_video_dir=str(root/'Mac'),record_video_size=size)
                    response=ctx.request.post(origin+'/api/v1/auth/login',headers={'Origin':origin},
                        data={'username':'admin','password':password})
                    assert response.ok
                    page=ctx.new_page()
                    page.set_default_timeout(10000)
                    page.goto(origin+'/')
                    page.wait_for_selector('[data-widget=tasks]:not(.wide)')
                    assert page.locator('[data-widget=backups]').count()==0
                    page.click('#host-actions summary')
                    page.click('#btn-remote-access')
                    page.wait_for_selector('.access-dialog [data-revoke]')
                    assert not page.locator('[data-peer-config] pre').is_visible()
                    assert page.inner_text('[data-tunnel-url]') == 'https://10.210.77.1:'+remote+'/'
                    page.wait_for_timeout(1400)
                    page.click('.access-dialog [data-revoke]')
                    page.wait_for_selector('.access-dialog form')
                    assert not ctx.request.get(origin+'/api/v1/wireguard').json()['active']
                    page.click('.access-dialog [data-close]')
                    print(version,'· Mac revoked Astra dashboard grant',flush=True)
                    print(version,'· WebView widget and width arrived in Chrome',flush=True)
                    page.wait_for_timeout(1200)
                    assert page.locator('[data-widget=alerts] [data-review-error=vm-ui]').is_visible()
                    page.locator('[data-widget=applications] [data-review-error=vm-ui]').click()
                    page.wait_for_selector('[data-guest-error]:visible')
                    assert 'start Local model' in page.inner_text('[data-guest-error]')
                    page.wait_for_timeout(1400)
                    page.click('[data-related-guest=vm-model]')
                    page.wait_for_selector('[data-related-guest=vm-ui]:visible')
                    assert not page.locator('[data-guest-error]').count()
                    page.wait_for_timeout(1100)
                    page.click('[data-related-guest=vm-ui]')
                    page.wait_for_selector('[data-guest-error]:visible')
                    print(version,'· Autostart failure, stopped model and return link verified',flush=True)
                    page.locator('[data-select=store]:visible').first.click()
                    cards=page.locator('.store-card')
                    chrome=cards.evaluate_all('''cards=>cards.map(c=>[c.dataset.app||(c.querySelector('#wg-access')?'wireguard':''),
                        c.querySelector('.astra-report').dataset.result,c.querySelector('.astra-report p').textContent])''')
                    assert len(chrome)==27 and {row[0] for row in chrome}==expected
                    for name,result,note in chrome:
                        assert result==('Limited' if name in limited else 'Passed') and len(note)>25,name
                    page.select_option('#store-result','Limited')
                    assert page.locator('.store-card:visible').count()==len(limited)
                    page.click('[data-app=pihole] summary')
                    page.wait_for_timeout(1600)
                    page.select_option('#store-result','')
                    page.click('[data-install=immich]')
                    assert page.is_checked('#photo-auto') and page.is_disabled('#fb-password')
                    assert 'RAM target 2048 MiB including 1024 MiB for databases' in page.inner_text('#cg-plan')
                    page.wait_for_timeout(1700)
                    page.uncheck('#photo-auto')
                    assert page.is_visible('#photo-deps') and 'RAM target 1024 MiB' in page.inner_text('#cg-plan')
                    page.wait_for_timeout(1300)
                    page.click('#service-editor .modal-close')
                    page.locator('[data-select=datacenter]:visible').first.click()
                    print(version,'· Chrome automatic and manual Immich previews passed',flush=True)
                    page.click('[data-pin$=":vm-gitea"]')
                    page.wait_for_selector('[data-pin][aria-pressed=true]')
                    page.click('[data-edit=edit]')
                    page.click('[data-edit=add-backups]')
                    page.wait_for_timeout(1100)
                    page.click('[data-edit=save]')
                    page.wait_for_selector('[data-edit=edit]')
                    saved=ctx.request.get(origin+'/api/v1/dashboard').json()
                    assert len(saved['favorites'])==1 and saved['favorites'][0].endswith(':vm-gitea')
                    assert saved['widgets'][-1]['id']=='backups'
                    page.wait_for_timeout(3200)
                    clip=page.video
                    ctx.close()
                    clip.path().rename(root/'Mac'/(stamp+'.webm'))
                elif 'INSTRUMENTATION_STATUS: storeReports=' in line:
                    android=json.loads(base64.b64decode(line.split('storeReports=',1)[1].strip(),validate=True))
                    assert not matched and sorted(android)==sorted(chrome)
                    matched=True
                elif 'INSTRUMENTATION_STATUS: dashboardFrame=' in line:
                    received.extend(base64.b64decode(line.split('dashboardFrame=',1)[1].strip(),validate=True))
                    assert len(received)<32<<20
                elif 'dashboard '+version+' PASS' in line:
                    complete=True
                elif 'error=' in line or 'DashboardCheck.java:' in line or 'Upgrade.java:' in line:
                    errors.extend(re.findall(r'(?:DashboardCheck|Upgrade)\.java:\d+|WebView [a-z]+|[\w.]+(?:Exception|Error)',line))
            assert device.wait()==0 and complete and matched and received[4:8]==b'ftyp',errors
            with target.open('xb') as stream:
                stream.write(received)
            for name,result,note in sorted(android):
                print('Store UI',apk_sha,name,result,hashlib.sha256(note.encode()).hexdigest())
            print('Store UI only · 26 catalogue entries and DroidX matched across Android and Chrome ·',stamp)
            print(version,'· Chrome favorite and backup widget synced to WebView, layout, reload and both Immich previews passed',flush=True)
        finally:
            if device.poll() is None:
                device.terminate()
                device.wait(timeout=10)
            browser.close()
            if port:
                sp.run(['adb','forward','--remove','tcp:'+port],check=True)


if __name__=='__main__':
    run(*sys.argv[1:])
