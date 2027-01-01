"""Run an isolated ARM64 Gitea binary upgrade and encrypted rollback drill."""
import argparse
import hashlib
import json
from contextlib import ExitStack
import os
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess as sp
import sys
import tempfile
import time

import requests


def adb(*args):
    return sp.check_output(['adb', *args], text=True, timeout=120).strip()


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def verify_digest(path, expected):
    with open(path, 'rb') as f:
        require(hashlib.file_digest(f,'sha256').hexdigest()==expected,'Unexpected file digest')


def service(stage, port, tmp, password, expected):
    local = adb('forward','tcp:0','tcp:'+port)
    require(local.isdigit(),'Invalid forwarded port')
    try:
        base='http://127.0.0.1:'+local
        with requests.Session() as client:
            client.trust_env=False
            deadline=time.monotonic()+80
            while True:
                try:
                    r=client.get(base+'/api/v1/version',timeout=3,allow_redirects=False)
                    if r.status_code==200:
                        break
                except requests.RequestException:
                    pass
                require(time.monotonic()<deadline,'Guest startup timeout')
                time.sleep(1)
            version=r.json()['version']
            want='1.23.6' if stage in ('baseline','restored') else '1.23.8'
            require(version==want,'Unexpected Gitea version')
            client.auth=('server-admin',password)
            def api(method,path,**kwargs):
                r=client.request(method,base+'/api/v1/'+path,timeout=40,allow_redirects=False,**kwargs)
                require(r.status_code in (200,201),'Gitea API status '+str(r.status_code))
                return r.json()
            require(api('GET','user')['login']=='server-admin','Login mismatch')
            repo=base+'/server-admin/upgrade-lab.git'
            ask=tmp/'ask.sh'
            ask.write_text('#!/bin/sh\ncase "$1" in *Username*) echo server-admin;; *) echo "$LAB_PASS";; esac\n')
            ask.chmod(0o700)
            env=dict(PATH=os.environ['PATH'],HOME=str(tmp),LAB_PASS=password,GIT_ASKPASS=str(ask),
                     GIT_TERMINAL_PROMPT='0',LC_ALL='C',GIT_CONFIG_NOSYSTEM='1')
            def git(*args):
                return sp.check_output(['git',*args],cwd=tmp,env=env,stderr=sp.PIPE,timeout=55,text=True).strip()
            if stage=='baseline':
                api('POST','user/repos',json={'name':'upgrade-lab','private':True,'default_branch':'main'})
                git('init','-b','main')
                (tmp/'sample.txt').write_text(secrets.token_hex(256))
                git('add','sample.txt')
                git('-c','user.name=DroidVE Lab','-c','user.email=test@droidve.invalid','commit','-m','Before upgrade')
                git('push',repo,'main')
                expected=git('rev-parse','HEAD')
            require(git('ls-remote',repo,'refs/heads/main').split()[0]==expected,'Commit changed')
            def check_api_head(sha):
                path='repos/server-admin/upgrade-lab/'
                require(api('GET',path+'git/commits/'+sha)['sha']==sha,'Commit API mismatch')
                for i in range(15):
                    r=client.get(base+'/api/v1/'+path+'branches/main',timeout=10,allow_redirects=False)
                    if r.status_code==200 and r.json()['commit']['id']==sha:
                        return
                    time.sleep(1)
                info=api('GET',path.rstrip('/'))
                print('Branch API status',r.status_code,'empty',info.get('empty'),'default branch',info.get('default_branch'),file=sys.stderr)
                raise RuntimeError('Branch API did not converge')
            check_api_head(expected)
            if stage=='updated':
                print('Original HEAD retained across binary change PASS',flush=True)
                (tmp/'sample.txt').write_text(secrets.token_hex(256))
                git('add','sample.txt')
                git('-c','user.name=DroidVE Lab','-c','user.email=test@droidve.invalid','commit','-m','After upgrade')
                git('push',repo,'main')
                new_head=git('rev-parse','HEAD')
                require(new_head!=expected and git('rev-parse','HEAD^')==expected,'Invalid commit history')
                require(git('ls-remote',repo,'refs/heads/main').split()[0]==new_head,'Updated push failed')
                check_api_head(new_head)
                expected=new_head
            git('clone','-q','--branch','main',repo,stage)
            git('-C',stage,'fsck','--full')
            require(git('-C',stage,'rev-parse','HEAD')==expected,'Clone mismatch')
            print(stage,version,'login and Git commit',expected[:12],'PASS',flush=True)
            return expected
    finally:
        adb('forward','--remove','tcp:'+local)


def maintenance_browser(stack, recording, result):
    from playwright.sync_api import sync_playwright
    static=Path(__file__).resolve().parents[1]/'core/internal/webui/static'
    js=(static/'app.js').read_text()
    maintenance=(js[js.index('function formatBytes('):js.index('function formatTime(')]+
                 js[js.index('function showPatchProgress('):js.index('function bindServiceActions()')])
    browser=stack.enter_context(sync_playwright()).chromium.launch(channel='chrome',headless=True)
    stack.callback(browser.close)
    size=dict(width=1280,height=900)
    context=browser.new_context(viewport=size,record_video_dir=str(recording),record_video_size=size)
    page=context.new_page()
    def finish():
        video=page.video
        context.close()
        video.path().rename(recording/(time.strftime('%Y%m%d-%H%M%S')+'-Gitea patch dialog.webm'))
    stack.callback(finish)
    page.set_content('<h1>DroidVE · Gitea</h1><p>ARM64 worker · isolated upgrade rehearsal</p>')
    page.add_style_tag(path=str(static/'styles.css'))
    page.add_script_tag(content="""
        const esc=s=>s, calls=[];
        function showToast(message){throw Error(message)}
        function recoveryDialog(node,guest,at){window.selected=at}
        async function api(method,url,body) {
            calls.push(body);
            if(body.action==='check')return window.statusData;
            return new Promise(resolve=>window.completePatch=resolve);
        }
    """+maintenance)
    page.evaluate("r=>{window.statusData=r;return maintenance('lab','gitea')}",result)
    for width in (360,1280):
        page.set_viewport_size(dict(width=width,height=900))
        require(page.evaluate("document.querySelector('.modal-body').scrollWidth<=document.querySelector('.modal-body').clientWidth"),'Dialog overflow')
    cached=result['Binary']['CachedBytes']
    require(page.locator('[data-cached-patch]').is_visible()==bool(cached),'Cache notice mismatch')
    require(page.locator('[data-binary-patch]').inner_text().startswith('Resume')==bool(cached),'Resume action mismatch')
    page.wait_for_timeout(1400)
    page.once('dialog',lambda dialog:dialog.dismiss())
    page.locator('[data-binary-patch]').click()
    require(page.evaluate('calls.length===1'),'Cancel submitted patch')
    page.once('dialog',lambda dialog:dialog.accept())
    page.locator('[data-binary-patch]').click()
    return page


def drill(args,tmp,remote):
    cached=107750400 if args.resume else 0
    password=secrets.token_urlsafe(27)
    for src,name in [(args.runtime/'droidve-runtime','droidve-runtime'),(args.runtime/'droidve-extract','droidve-extract'),
                     (args.test,'test'),(args.base,'base.tar.gz')]:
        adb('push',src,remote+'/'+name)
    cmd=(f'cd {remote} && chmod 700 test droidve-runtime droidve-extract && '
         f'TMPDIR={remote} DVE_GITEA_LAB={remote} ./test -test.run "^TestGiteaBinaryRecovery$" -test.v -test.timeout 35m')
    with ExitStack() as stack, sp.Popen(['adb','shell','-T',cmd],stdin=sp.PIPE,stdout=sp.PIPE,text=True) as proc:
        def reply(value):
            proc.stdin.write(value+'\n')
            proc.stdin.flush()
        try:
            baseline=latest=page=None
            stages=[]
            checks=0
            reply(password)
            for raw in proc.stdout:
                line=raw.strip()
                if line.startswith('READY '):
                    _,stage,port=line.split()
                    require(port.isdigit(),'Invalid service port')
                    head=service(stage,port,tmp,password,baseline if stage=='restored' else latest)
                    if stage=='baseline':
                        baseline=head
                    if stage!='restored':
                        latest=head
                    stages.append(stage)
                    reply('verified')
                elif line.startswith('DATABASE '):
                    path=line.split(' ',1)[1]
                    require(path.startswith(remote+'/') and '..' not in path and re.fullmatch(r'[/a-zA-Z0-9._-]+',path),'Invalid DB path')
                    db=tmp/'verify.db'
                    with db.open('wb') as f:
                        sp.run(['adb','exec-out','cat',path],stdout=f,check=True,timeout=30)
                    conn=sqlite3.connect(db.as_uri()+'?mode=ro',uri=True)
                    try:
                        require(conn.execute('pragma integrity_check').fetchall()==[('ok',)],'Database integrity failed')
                        require(conn.execute("select count(*) from repository where name='upgrade-lab'").fetchone()==(1,),'Repository missing')
                    finally:
                        conn.close()
                    checks+=1
                    print('SQLite integrity and repository row PASS',flush=True)
                    reply('integrity')
                elif line=='CANDIDATE':
                    if args.device_cache:
                        directory=args.device_cache
                        require(re.fullmatch(r'/data/local/tmp/dve-cache[.]\w{8}',directory),'Unexpected cache directory')
                        prefix=directory+'/prefix'
                        cached=int(adb('shell','stat','-c','%s',prefix))
                        require(0<cached<109847552,'Invalid cached length')
                        with args.binary.open('rb') as reference:
                            digest=hashlib.sha256(reference.read(cached)).hexdigest()
                        require(adb('shell','sha256sum',prefix).split()[0]==digest,'Damaged network prefix')
                        adb('shell','cp',prefix,remote+'/prefix')
                        print('Verified on-device HTTPS prefix:',cached,'bytes',flush=True)
                        reply('device-cache')
                        continue
                    if args.download:
                        print('Astra worker downloading the pinned patch via HTTPS',flush=True)
                        reply('download')
                        continue
                    verify_digest(args.binary,'2808f758d4a22cb7e325cca98b3f2e995dcc2b6f727110b3105a3c8dadf0fdd7')
                    adb('push',args.binary,remote+'/candidate')
                    adb('shell','chmod','700',remote+'/candidate')
                    reply('resume' if args.resume else 'staged')
                elif line.startswith('PATCHPROGRESS '):
                    status=json.loads(line.split(' ',1)[1])
                    if page:
                        page.evaluate("p=>showPatchProgress(document.querySelector('dialog'),p)",status)
                        require(page.locator('[data-patch-progress] progress').is_visible(),'Progress bar missing')
                        if status['phase']=='downloading':
                            require(page.locator('[data-patch-progress] progress').evaluate('el=>el.value')==status['received'],'Progress mismatch')
                elif line.startswith('MAINTENANCE '):
                    result=json.loads(line.split(' ',1)[1])
                    binary=result['Binary']
                    if binary['Installed']=='1.23.6':
                        require(binary['Stopped'] and binary['Configured'] and binary['Target']=='1.23.8','Invalid patch offer')
                        require(binary['CachedBytes']==cached and binary['TotalBytes']==109847552,'Unexpected cache status')
                        request=dict(action='gitea-patch',revision=binary['Revision'])
                        if args.recording:
                            page=maintenance_browser(stack,args.recording,result)
                            require(page.evaluate('calls[1]')==request,'Unexpected patch payload')
                            request=page.evaluate("calls[1]")
                            print('Dashboard cancel and confirmation PASS',flush=True)
                        reply(json.dumps(request))
                    else:
                        require(binary['Installed']=='1.23.8' and binary['RestoreAt'],'Missing restore shortcut')
                        if page:
                            page.evaluate('r=>window.completePatch(r)',result)
                            page.wait_for_timeout(1600)
                            page.locator('[data-binary-restore]').click()
                            require(page.evaluate('window.selected')==binary['RestoreAt'],'Wrong restore point')
                            stack.close()
                            print('Dashboard selected the exact recovery point PASS',flush=True)
                        reply('confirmed')
                elif 'HTTPS range' in line or 'Missing backup' in line or 'Encrypted pre-update' in line or line.startswith(('--- PASS','--- FAIL')):
                    print(line,flush=True)
                elif 'gitea_upgrade_test.go:' in line:
                    print(line.replace(password,'[redacted]'),file=sys.stderr)
            require(proc.wait()==0 and checks==5 and stages==['baseline','updated','restarted','restored','preserved'],'Incomplete rehearsal')
        finally:
            proc.stdin.close()


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    for key in ('runtime','test','base','binary'):
        parser.add_argument(key,type=Path)
    source=parser.add_mutually_exclusive_group()
    source.add_argument('--resume',action='store_true',help='Seed a partial file and resume the last 2 MiB over HTTPS on Astra')
    source.add_argument('--device-cache',help='Resume from a previous Astra HTTPS transfer in a disposable dve-cache directory')
    source.add_argument('--download',action='store_true',help='Use the real ARM64 worker HTTPS download instead of staging a local copy')
    parser.add_argument('--recording',type=Path,help='Exercise the dashboard dialog in Chrome and save a recording')
    args=parser.parse_args()
    require(os.environ.get('ANDROID_SERIAL'),'Select test device')
    verify_digest(args.base,'f11e73f4f871d16c60819c1b0fe2f56fa99e3d9d9714d7019b5d3b1ee966edd3')
    verify_digest(args.binary,'2808f758d4a22cb7e325cca98b3f2e995dcc2b6f727110b3105a3c8dadf0fdd7')
    print('Debian appliance and ARM64 candidate hashes verified',flush=True)
    remote=adb('shell','mktemp -d /data/local/tmp/dve-gitea.XXXXXXXX')
    require(re.fullmatch(r'/data/local/tmp/dve-gitea[.]\w{8}',remote),'Invalid fixture directory')
    try:
        with tempfile.TemporaryDirectory() as tmp:
            drill(args,Path(tmp),remote)
    finally:
        adb('shell','rm','-rf',remote)
