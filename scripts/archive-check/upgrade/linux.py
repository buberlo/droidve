"""Rehearse Linux shells against an empty, isolated Android installation."""
import base64, json, os, secrets, socket, subprocess as sp, sys, time
from pathlib import Path
import requests, websocket
from concurrent.futures import ThreadPoolExecutor, wait
from playwright.sync_api import sync_playwright

if not __debug__ or not os.environ.get("ANDROID_SERIAL"):
    raise SystemExit("Select the isolated test device and enable assertions")
web=os.environ.get('DROIDVE_WEB_CHECK')=='1'
services=web or os.environ.get('DROIDVE_DATA_CHECK')=='1'
suite='Web services' if web else 'Data services' if services else 'Linux'
ports=[]
def forward(remote):
    port=sp.check_output(['adb','forward','tcp:0','tcp:'+remote],text=True).strip()
    ports.append(port)
    return port

def run(line):
    remote,done,password,ca=line.split()
    origin='https://127.0.0.1:'+forward(remote)
    finish=int(forward(done))
    success=False
    try:
        Path('linux.crt').write_bytes(base64.b64decode(ca))
        s=requests.Session()
        s.verify='linux.crt'
        s.trust_env=False
        s.headers['Origin']=origin
        def api(path,body=None,method=None,**kw):
            r=s.request(method or ('POST' if body is not None else 'GET'),origin+'/api/v1/'+path,json=body,timeout=1500 if path.endswith("/instances") and body else 600,**kw)
            if not r.ok:
                print('HTTP',r.status_code,path,flush=True)
                if path.endswith('/instances') and body and body.get('appliance') in ('debian-shell','alpine','ubuntu','node-red'):
                    print('Create error',r.text[:250].replace(password,'hidden'),flush=True)
                r.raise_for_status()
            return r.json() if r.content and method!='DELETE' else {}
        api('auth/login',dict(username='admin',password=password))
        node,=api('cluster/resources')['nodes']
        assert node['name']=='Policy Lab'
        root='nodes/'+node['id']
        path=root+'/instances'
        def shell(url,cmd,proof):
            time.sleep(2)
            ws=websocket.create_connection('wss'+origin[5:]+'/api/v1/'+url+'/console',
                cookie='droidve_session='+s.cookies['droidve_session'],sslopt={'ca_certs':'linux.crt'},timeout=15)
            try:
                ws.send(json.dumps(dict(type='input',data=cmd+'\n')))
                for _ in range(20):
                    time.sleep(.5)
                    if proof in api(url+'/logs')['logs']:return
                raise AssertionError('missing shell response')
            finally:ws.close()
        names=['postgresql','redis','mosquitto'] if services else ['debian-shell','ubuntu','alpine']
        if web:
            names=['filebrowser','node-red','code-server','nextcloud']
        if selected:=os.environ.get('DROIDVE_CHECK_APP'):
            assert selected in names
            names=[selected]
        for name in names:
            assert not api(path).get('instances')
            report(name+'   Installing')
            spec=dict(name='trial-'+name,appliance=name,start=True)
            if services:
                secret=secrets.token_urlsafe(27)
                if name!='node-red':spec['env']={'DVE_INITIAL_PASSWORD':secret}
            with ThreadPoolExecutor(max_workers=1) as pool, requests.Session() as monitor:
                monitor.verify=s.verify
                monitor.trust_env=False
                monitor.cookies.update(s.cookies)
                pending=pool.submit(api,path,spec)
                last=None
                while not wait([pending], timeout=5).done:
                    try:
                        status=monitor.get(origin+'/api/v1/cluster/resources',timeout=6)
                        status.raise_for_status()
                        for n in status.json()['nodes']:
                            for instance in n.get('instances') or []:
                                progress=instance.get('installation')
                                if instance['name']!=spec['name'] or not progress:continue
                                stage=progress.get('stage') or ('Unpacking' if progress.get('unpacking') else 'Downloading')
                                step=(stage,progress.get('layer'),progress.get('layers'),progress.get('received'))
                                if step!=last:
                                    print(name,'worker progress',*step,flush=True)
                                    last=step
                    except requests.RequestException:
                        print(name,'progress unavailable',flush=True)
                guest=pending.result()
            if guest.get('start_error'):
                raise AssertionError('Start failed: '+guest['start_error'][:180])
            url=path+'/'+guest['id']
            token=secrets.token_hex(18)
            def read(u,write=False):
                if services:
                    if web:from web_services import check
                    else:from data_services import check
                    instance,=[x for x in api(path)['instances'] if path+'/'+x['id']==u]
                    assert instance['status']=='RUNNING' and secret not in str(instance)
                    port=int(forward(str(instance['ports'][0]['guest'])))
                    if name=='code-server':
                        from web_services import editor
                        import web_services
                        endpoint=web_services.ready(port)
                        phase='save' if write else 'restart' if u==url else 'recovery'
                        editor(browser,Path(os.environ['DROIDVE_DASHBOARD_RECORDINGS'])/'Mac',
                               endpoint,secret,token,write,phase)
                    else:
                        check(name,port,secret,token,write)
                elif write:
                    shell(url,". /etc/os-release; printf '%s%s' "+token[:18]+" "+token[18:]+" >/root/test-data; echo $ID:$(cat /root/test-data)",name.split('-')[0]+':'+token)
                else:
                    prefix=secrets.token_hex(8)
                    shell(u,'printf '+prefix+'; cat /root/test-data; echo',prefix+token)
            read(url,True)
            report(name+('   100 MiB retry verified' if name=='filebrowser' else '   HTTP flow response passed' if name=='node-red' else '   Authenticated write and read passed' if services else '   OS identity and file write passed'))
            api(url+'/stop',{})
            api(url+'/start',{})
            read(url)
            report(name+'   Restart and readback passed')
            api(url+'/stop',{})
            api(url+'/snapshots',dict(name='fixture'))
            snap,=api(url+'/snapshots')['snapshots']
            kit=api('recovery-kit',{})
            with s.post(origin+'/api/v1/'+url+'/snapshots/'+snap['id']+'/backup',
                        data=dict(password=secrets.token_urlsafe(27),recipient=kit['public']),stream=True,timeout=600) as response:
                response.raise_for_status()
                with open('trial.backup','wb') as f:
                    for part in response.iter_content(1<<20):f.write(part)
            report(name+'   Encrypted export passed')
            with open('trial.backup','rb') as f:
                restored=api(root+'/backups',method='POST',data=f,params=dict(name='restored',port=16437 if services else 0),
                    headers={'Content-Type':'application/octet-stream','X-DroidVE-Kit':'1',
                             'X-DroidVE-Unlock':base64.b64encode(kit['secret'].encode()).decode()})
            assert restored['id']!=guest['id'] and restored['status']=='STOPPED'
            copy=path+'/'+restored['id']
            api(copy+'/start',{})
            read(copy)
            report(name+'   Recovery Kit and restored data passed')
            api(copy+'/stop',{})
            for u in [copy,url]:api(u,method='DELETE')
            Path('trial.backup').unlink()
            assert not api(path).get('instances')
            report(name+'   Cleanup passed')
        success=True
    finally:
        with socket.create_connection(('127.0.0.1',finish),timeout=5) as conn:conn.sendall(bytes([success]))

with sync_playwright() as pw:
    browser=pw.chromium.launch(channel='chrome',headless=True)
    root=Path(os.environ['DROIDVE_DASHBOARD_RECORDINGS'])/'Mac'
    ctx=browser.new_context(record_video_dir=str(root),viewport=dict(width=1280,height=800),record_video_size=dict(width=1280,height=800))
    page=ctx.new_page()
    page.set_content('<style>body{background:#102039;color:white;margin:54px;font:18px system-ui}pre{line-height:1.55;color:#8ce6d0}</style><h1>DroidVE &nbsp; / &nbsp; '+suite+' recovery</h1>Isolated Android worker · ARM64 · Test data<pre></pre>')
    def report(msg):
        print(msg,flush=True)
        page.evaluate("s=>document.querySelector('pre').textContent+=s+'\\n'",msg)
    print(suite,'APK',sys.argv[1],flush=True)
    proc=sp.Popen(['adb','shell','am','instrument','-w','-e','phase','linux','de.droidve.rehearsaltest/de.droidve.app.Upgrade'],stdout=sp.PIPE,text=True)
    passed=False
    try:
        for line in proc.stdout:
            if "Upgrade.java:" in line or "ServiceBase.java:" in line or "INSTRUMENTATION_RESULT: error=" in line:print(line.strip()[:200],flush=True)
            if 'INSTRUMENTATION_STATUS: linuxReady=' in line:run(line.split('linuxReady=',1)[1])
            if 'linux 1.0.0-rc.2 PASS' in line:passed=True
        assert proc.wait()==0 and passed
    finally:
        for port in ports:sp.run(['adb','forward','--remove','tcp:'+port],check=True)
        page.wait_for_timeout(1500)
        video=page.video
        ctx.close()
        video.path().rename(root/(time.strftime('%Y%m%d-%H%M%S')+'-'+suite+' recovery rehearsal.webm'))
        browser.close()
