"""Run the staged guest helper's iPad branch in a disposable local Simulator."""
import os
from pathlib import Path
import plistlib
import secrets
import subprocess
import tempfile
import time


def sim(*args, timeout=60):
    return subprocess.check_output(['xcrun', 'simctl', *args], text=True, timeout=timeout).strip()


def exchange(folder, command, data=b''):
    token = secrets.token_bytes(8)
    request = command + token + data
    with (folder / 'idroid-clip-out').open('rb+', buffering=0) as response:
        os.set_blocking(response.fileno(), False)
        with os.fdopen(os.open(folder / 'idroid-clip-in', os.O_WRONLY | os.O_NONBLOCK), 'wb', buffering=0) as sink:
            if sink.write(request) != len(request):
                raise RuntimeError('Incomplete clipboard request')
        for _ in range(100):
            reply = response.read(4096)
            if reply:
                if reply[1:9] != token or reply[0] != 1:
                    raise RuntimeError(f'Unexpected helper response, status {reply[0]}')
                return reply[9:]
            time.sleep(.05)
    raise TimeoutError('No clipboard reply')


def test(device, app):
    sim('boot', device)
    sim('bootstatus', device, timeout=180)
    sim('install', device, app)
    identifier = 'dev.idroid.install'
    folder = Path(sim('get_app_container', device, identifier, 'data')) / 'Library/Caches'
    for attempt in range(2):
        sim('launch', '--terminate-running-process', device, identifier)
        for _ in range(100):
            if (folder / 'idroid-clip-in').is_fifo() and (folder / 'idroid-clip-out').is_fifo():
                break
            time.sleep(.1)
        else:
            raise TimeoutError('iPad helper did not create its pipes')
        time.sleep(2)
        for payload in ['DroidVE – iPad ✓'.encode(), b'x' * 4087]:
            exchange(folder, b'W', payload)
            if exchange(folder, b'R') != payload:
                raise RuntimeError('Clipboard bytes changed')
        print('iPad helper launch', attempt + 1, 'passed Unicode and 4087-byte round trips')


if __name__ == '__main__':
    work = Path(os.environ.get('DROIDVE_WORK_DIR', '.droidve-work')).resolve()
    src = work / 'build/apk/apple'
    with tempfile.TemporaryDirectory() as tmp:
        app = Path(tmp) / 'Install.app'
        app.mkdir()
        info = plistlib.loads((src / 'guest/share/Info.plist').read_bytes(), fmt=plistlib.FMT_XML)
        info['CFBundleSupportedPlatforms'] = ['iPhoneSimulator']
        (app / 'Info.plist').write_bytes(plistlib.dumps(info))
        cmd = ['xcrun', '--sdk', 'iphonesimulator', 'clang', '-target', 'arm64-apple-ios16.0-simulator',
               '-O1', '-fobjc-arc', '-larchive', 'guest/share/main.m', 'guest/share/Preview.m',
               'guest/clipboard/main.m', '-o', app / 'Install']
        for framework in ('Foundation', 'UIKit', 'UniformTypeIdentifiers', 'ImageIO',
                          'CoreGraphics', 'QuartzCore', 'FileProvider'):
            cmd.extend(['-framework', framework])
        subprocess.run(cmd, check=True, cwd=src)
        subprocess.run(['codesign', '-f', '-s', '-', app], check=True)
        device = sim('create', 'DroidVE clipboard test', 'com.apple.CoreSimulator.SimDeviceType.iPad-mini-6th-generation')
        print('Created disposable iPad mini', device)
        try:
            test(device, app)
        finally:
            try:
                sim('shutdown', device)
            finally:
                sim('delete', device)
