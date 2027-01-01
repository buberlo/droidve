"""Two independent Chrome profiles against a disposable Android controller only."""
import os
import hashlib
import json
import re
import subprocess as sp
import sys
import ssl
import websocket

from playwright.sync_api import sync_playwright

CONNECT = """([id, expected]) => new Promise(resolve => {
  const ws = new WebSocket('wss://'+location.host+'/api/v1/vms/native/'+id+'/screen','binary');
  window.channel=ws;
  window.closedAt=0;
  window.opened=false;
  ws.onopen=()=>{window.opened=true};
  ws.binaryType='arraybuffer';
  const timer=setTimeout(()=>resolve('timeout'),1200);
  ws.onmessage=e=>{
    clearTimeout(timer);
    const bytes=new Uint8Array(e.data);
    resolve(bytes.length===1 && bytes[0]===expected?'owner':'unexpected');
  };
  ws.onclose=()=>{window.closedAt=Date.now();clearTimeout(timer);resolve('closed')};
})"""


def handshake_status(origin, name, page):
    # Only the ephemeral adb loopback forward with the disposable test CA.
    assert re.fullmatch(r'https://127[.]0[.]0[.]1:[0-9]+',origin)
    cookies='; '.join(c['name']+'='+c['value'] for c in page.context.cookies(origin))
    try:
        conn=websocket.create_connection(origin.replace('https:', 'wss:')+'/api/v1/vms/native/'+name+'/screen',
            cookie=cookies, origin=origin, subprotocols=['binary'], timeout=1,
            sslopt={'cert_reqs':ssl.CERT_NONE},http_no_proxy=['127.0.0.1'])
    except websocket.WebSocketBadStatusException as failure:
        return failure.status_code
    conn.close()
    return 101


def exchange(page, name, op, filename, status, data=''):
    code, body, cache=page.evaluate("""async ([name,op,file,data])=>{
        const response=await fetch('/api/v1/vms/native/'+name+'/files/'+op+'/'+file,{
            method:'POST',headers:{'X-DroidVE':'1'},body:data
        });
        return [response.status,await response.text(),response.headers.get('Cache-Control')];
    }""",[name,op,filename,data])
    assert code==status,(name,op,status,code)
    if status==200:
        assert cache=='no-store'
    return body


def verify_exchange(owner, contender, name, mode, enabled):
    filename=f'fixture-{mode}.txt'
    data=f'{name} synthetic fixture {mode}'
    for op in ('get','put','list'):
        exchange(contender,name,op,filename,403,'denied')
    if not enabled:
        for op in ('get','put','list'):
            exchange(owner,name,op,filename,403,'denied')
        return
    assert exchange(owner,name,'put',filename,200,data)==hashlib.sha256(data.encode()).hexdigest()
    exchange(owner,name,'put',filename,409,'replacement')
    assert exchange(owner,name,'get',filename,200)==data
    assert sorted(json.loads(exchange(owner,name,'list',filename,200)))==[f'fixture-{i}.txt' for i in range(1,mode+1)]
    # A grant belongs to one console, including when a previous panel's files remain.
    exchange(owner,'windows' if name!='windows' else 'ios','get',filename,403)


def run(test, version):
    if not __debug__ or not os.environ.get('ANDROID_SERIAL') or test != 'de.droidve.rehearsaltest':
        raise RuntimeError('Select an isolated Android rehearsal')
    cases = [(name, mode) for name in ('ios','ipados','macos','tvos','watchos','windows') for mode in (1,2)]
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel='chrome',headless=True)
        device = sp.Popen(['adb','shell','am','instrument','-w','-e','phase','browsers',
                           test+'/de.droidve.app.Upgrade'],stdout=sp.PIPE,text=True)
        port = None
        complete = False
        pages = []
        try:
            for line in device.stdout:
                if 'INSTRUMENTATION_STATUS: browserSetup=' in line:
                    remote, password = line.split('browserSetup=',1)[1].split()
                    assert remote.isdecimal() and not pages
                    port = sp.check_output(['adb','forward','tcp:0','tcp:'+remote],text=True).strip()
                    origin = 'https://127.0.0.1:'+port
                    for _ in range(2):
                        ctx = browser.new_context(ignore_https_errors=True)
                        response = ctx.request.post(origin+'/api/v1/auth/login',
                            data={'username':'admin','password':password},headers={'Origin':origin})
                        assert response.ok
                        page=ctx.new_page()
                        def status(message):
                            if message.type=='error' and 'WebSocket' in message.text:
                                print('Handshake diagnostic',re.findall(r'ERR_[A-Z_]+|\b[45]\d\d\b',message.text),flush=True)
                        page.on('console',status)
                        response=page.goto(origin+'/api/v1/cluster/resources')
                        assert response.status==200, response.status
                        pages.append(page)
                    assert pages[0].context.cookies()!=pages[1].context.cookies()
                elif 'INSTRUMENTATION_STATUS: panel=' in line:
                    name, raw = line.split('panel=',1)[1].split()
                    mode=int(raw)
                    assert cases[0]==(name,mode)
                    owner, contender = pages if mode==1 else pages[::-1]
                    flags=int(name not in ("tvos","watchos"))
                    result=owner.evaluate(CONNECT,[name,flags])
                    if result!='owner':
                        raise AssertionError((name,result,owner.evaluate('window.opened'),handshake_status(origin,name,owner)))
                    assert contender.evaluate(CONNECT,[name,flags])=='closed',name
                    assert not contender.evaluate('window.opened'),name
                    assert handshake_status(origin,name,contender)==409,name
                    assert owner.evaluate('channel.readyState===WebSocket.OPEN'),name
                    verify_exchange(owner,contender,name,mode,flags)
                    # The controller sends the closing marker after 2500 ms.
                    # Sample well before that and include the remaining hold in the bound.
                    owner.wait_for_timeout(1250)
                    before=owner.evaluate('channel.readyState===WebSocket.OPEN ? Date.now() : 0')
                    assert before,name
                elif 'INSTRUMENTATION_STATUS: closing=' in line:
                    assert line.split('closing=',1)[1].strip()==name
                    owner.wait_for_function('window.closedAt>0',timeout=2000)
                    elapsed=owner.evaluate('window.closedAt')-before
                    assert 0<=elapsed<2000,elapsed
                    for op in ('get','put','list'):
                        exchange(owner,name,op,f'fixture-{mode}.txt',403,'closed')
                    cases.pop(0)
                    event='expired' if mode==2 else 'revoked'
                    print(version,'·',name,event,'·', 'file round trip' if flags else 'files disabled','· second profile refused · disconnect upper bound',elapsed,'ms',flush=True)
                elif 'browsers '+version+' PASS' in line:
                    complete=True
            assert device.wait()==0 and complete and not cases, cases
        finally:
            if device.poll() is None:
                device.terminate()
                device.wait(timeout=10)
            browser.close()
            if port:
                sp.run(['adb','forward','--remove','tcp:'+port],check=True)


if __name__=='__main__':
    run(*sys.argv[1:])
