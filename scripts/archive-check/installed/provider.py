"""Round-trip a synthetic network selection through Android's Downloads provider."""
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[3]
if not os.environ.get('ANDROID_SERIAL'):
    raise RuntimeError('Select the test device with ANDROID_SERIAL')
with tempfile.TemporaryDirectory() as tmp:
    folder = Path(tmp)/'Photos'/'Trip'
    folder.mkdir(parents=True)
    (folder/'sample.bin').write_bytes((bytes(range(251))*8356)[:2097152])
    (Path(tmp)/'Movies').mkdir()
    binary = Path(tmp)/'fixture'
    subprocess.run(['go','build','-o',binary,'.'],cwd=root/'scripts/nfs-fixture',check=True)
    with socket.socket() as sock:
        sock.bind(('127.0.0.1',0))
        port = sock.getsockname()[1]
    server = subprocess.Popen([binary,str(port)],cwd=tmp,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    try:
        time.sleep(0.5)
        if server.poll() is not None:
            raise RuntimeError('NFS fixture failed')
        device = subprocess.check_output(['adb','reverse','tcp:0',f'tcp:{port}'],text=True).strip()
        if not device.isdigit():
            raise RuntimeError('Invalid port')
        try:
            print('NFS disposable loopback share ready',flush=True)
            subprocess.run(['bash',Path(__file__).with_name('run.sh')],check=True,
                           env=dict(os.environ,DVE_PROVIDER_PORT=device))
        finally:
            subprocess.run(['adb','reverse','--remove','tcp:'+device],check=True)
    finally:
        server.terminate()
        server.wait(timeout=8)
