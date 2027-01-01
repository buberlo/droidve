"""Optional signed APK rehearsal. Only test the operator's two LAN addresses."""
import base64
import ipaddress
import json
import os
from pathlib import Path
import subprocess
import tempfile


def run(test, version):
    host, local = (os.environ[name] for name in ('DROIDVE_ASTRA_IP','DROIDVE_MAC_IP'))
    networks = [ipaddress.ip_network(n) for n in ('10.0.0.0/8','172.16.0.0/12','192.168.0.0/16')]
    if host == local or not all(any(ipaddress.ip_address(a) in n for n in networks) for a in (host,local)):
        raise ValueError('Select two distinct private IPv4 addresses')
    with tempfile.TemporaryDirectory() as tmp:
        ca = Path(tmp)/'controller.pem'
        with subprocess.Popen([os.environ['DROIDVE_WGCHECK'],'-host',host,'-local',local,'-ca',ca],
                              stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True) as peer:
            try:
                public = peer.stdout.readline().strip()
                if len(base64.b64decode(public,validate=True)) != 32:
                    raise RuntimeError('Invalid test public key')
                command = ['adb','shell','am','instrument','-w','-e','phase','tunnel','-e','local',local,
                           '-e','peer',public,'-e','recipient',Path('pub').read_text().strip(),
                           test+'/de.droidve.app.Upgrade']
                with subprocess.Popen(command,stdout=subprocess.PIPE,text=True) as device:
                    verified = expired = complete = False
                    errors=[]
                    for line in device.stdout:
                        if line.startswith('INSTRUMENTATION_STATUS: tunnel='):
                            grant=json.loads(base64.b64decode(line.split('=',1)[1]))
                            ca.write_bytes(base64.b64decode(grant.pop('ca')))
                            if grant['subnet'] != local+'/32' or not 0 < grant['remainingSeconds'] <= 60:
                                raise RuntimeError('Unexpected grant')
                            peer.stdin.write(json.dumps(grant)+'\n')
                            peer.stdin.flush()
                            for expected in ('Dashboard TLS PASS','LAN tcp PASS','LAN udp PASS','REVOKE'):
                                if peer.stdout.readline().strip()!=expected:
                                    raise RuntimeError('Missing '+expected)
                                if expected!='REVOKE':
                                    print('Signed APK · '+expected,flush=True)
                            verified=True
                        elif line.startswith('INSTRUMENTATION_STATUS: expiry=PASS') and verified:
                            peer.stdin.write('ok\n')
                            peer.stdin.flush()
                            if peer.stdout.readline().strip()!='Revocation PASS' or peer.wait(timeout=12):
                                raise RuntimeError('Expired peer still active')
                            print('Signed APK · expired peer denied on all three paths',flush=True)
                            expired=True
                        elif 'tunnel '+version+' PASS' in line:
                            complete=True
                        elif 'error=' in line or 'Exception' in line or 'Upgrade.java:' in line:
                            errors.append(line)
                    if device.wait() or not (verified and expired and complete):
                        Path('tunnel-error.log').write_text(''.join(errors))
                        raise RuntimeError('Incomplete APK tunnel test')
                    print('Signed APK · controller still authenticated after expiry',flush=True)
            finally:
                if peer.poll() is None:
                    peer.terminate()
