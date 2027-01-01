"""Exercise a disposable SMB or NFS share over ADB reverse."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import time


def adb(*args):
    return subprocess.check_output(['adb', *args], text=True).strip()


def drill(directory, port, args):
    protocol = args.protocol
    label = protocol+'-' + secrets.token_hex(16)
    disk = directory / (label + '.dve')
    with disk.open('xb') as f:
        f.write(f'DroidVE disk v1\n{label}\n1\n'.encode())
        f.truncate(4096 + (1 << 30))
    (directory / 'sample.iso').write_bytes(b'dve-test' * 8192)

    (directory/'Photos'/'Trip').mkdir(parents=True)
    (directory/'Photos'/'Trip'/'sample.bin').write_bytes(b'photo123'*65536)
    (directory/'Movies').mkdir()
    (directory/'Movies'/'private.bin').write_bytes(b'not in backup')

    def verify_image(count):
        if disk.stat().st_size != 4096 + (1 << 30):
            raise RuntimeError('Disk size changed')
        checksum = hashlib.sha256()
        zeros = bytes(1 << 20)
        with disk.open('rb') as f:
            if f.read(4096) != f'DroidVE disk v1\n{label}\n1\n'.encode().ljust(4096, b'\0'):
                raise RuntimeError('Disk header changed')
            for i in range(1024):
                block = f.read(1 << 20)
                if 1 <= i <= count:
                    if block != bytes([i]) * (1 << 20):
                        raise RuntimeError(f'Host mismatch in block {i}')
                    checksum.update(block)
                elif block != zeros:
                    raise RuntimeError(f'Unexpected write in block {i}')
        print(f'{protocol} host verified {count} MiB and untouched regions SHA-256 {checksum.hexdigest()}', flush=True)

    def start():
        command = [
            args.server.resolve(), '--listen_addr', f'127.0.0.1:{port}',
            '--advertise=false', '--guest=false', '--mount_dir', directory,
            '--share', 'Fixture']
        if protocol == 'NFS':
            command = [args.server.resolve(), str(port)]
        process = subprocess.Popen(command, cwd=directory, env=dict(os.environ, HOME=str(directory)),
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        time.sleep(1)
        if process.poll() is not None:
            raise RuntimeError('Fixture server failed to start')
        return process

    server = start()
    try:
        device_port = adb('reverse', 'tcp:0', f'tcp:{port}')
        if not device_port.isdigit():
            raise RuntimeError('Unexpected device port')
        try:
            d = adb('shell', 'mktemp -d /data/local/tmp/dve-smb.XXXXXX')
            if not re.fullmatch('/data/local/tmp/dve-smb[.]\\w{6}', d):
                raise RuntimeError('Unexpected temporary directory')
            try:
                adb('push', args.binary, d+'/test')
                command = (f'cd {d} && chmod 700 test && DVE_{protocol}_FIXTURE_PORT={device_port} '
                           f'DVE_{protocol}_FIXTURE_ID={label} TMPDIR={d} ./test '
                           f"-test.run '^Test{protocol}Rehearsal$' -test.v -test.timeout 180s")
                with subprocess.Popen(['adb','shell','-T',command], text=True,
                                      stdin=subprocess.PIPE, stdout=subprocess.PIPE) as runner:
                    resumed = restarted = offline = False
                    for line in runner.stdout:
                        print(line.rstrip(), flush=True)
                        if protocol+' interrupt at 50 MiB' in line:
                            server.terminate()
                            server.wait(timeout=8)
                            runner.stdin.write('offline\n')
                            runner.stdin.flush()
                        if protocol+' offline I/O rejected, reconnect requested' in line:
                            verify_image(50)
                            server = start()
                            runner.stdin.write('online\n')
                            runner.stdin.flush()
                            resumed = True
                        if protocol+' restart requested' in line:
                            server.terminate()
                            server.wait(timeout=8)
                            server = start()
                            runner.stdin.write('restarted\n')
                            runner.stdin.flush()
                            restarted = True
                        if protocol+' disconnect for restore' in line:
                            server.terminate()
                            server.wait(timeout=8)
                            runner.stdin.write('offline\n')
                            runner.stdin.flush()
                            offline = True
                    if runner.wait() or not resumed or not restarted or not offline:
                        raise RuntimeError('Incomplete device test')
                verify_image(100)
                print(protocol+' host-side 100 MiB verification PASS', flush=True)
            finally:
                adb('shell', f'unlink {d}/test && rmdir {d}')
        finally:
            adb('reverse', '--remove', 'tcp:'+device_port)
    finally:
        server.terminate()
        server.wait(timeout=8)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('server', type=Path)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--protocol', choices=['SMB','NFS'], default='SMB')
    args = parser.parse_args()
    if not os.environ.get('ANDROID_SERIAL'):
        parser.error('Select the test device with ANDROID_SERIAL')
    with socket.socket() as sock:
        sock.bind(('127.0.0.1',0))
        port = sock.getsockname()[1]
    with tempfile.TemporaryDirectory() as tmp:
        drill(Path(tmp), port, args)
