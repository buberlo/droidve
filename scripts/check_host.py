"""Measure DroidVE on a trusted LAN from a separate computer. See docs/v1.md."""
import argparse
import getpass
import json
import secrets
import subprocess
import re
import time
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import quote, urlsplit

import requests
import websocket


def origin(value):
    parts = urlsplit(value)
    if (parts.scheme != 'https' or not parts.hostname or parts.username is not None
            or parts.query or parts.fragment or parts.path not in ('', '/')):
        raise argparse.ArgumentTypeError('Expected an HTTPS origin without credentials')
    return value.rstrip('/')


def check_shell(base, session, ca, node, guest):
    path = '/nodes/{}/instances/{}/console'.format(
        quote(node, safe=''), quote(guest, safe=''))
    cookie = session.cookies['droidve_session']
    ws = websocket.create_connection('wss' + base[5:] + path, timeout=4,
        cookie='droidve_session=' + cookie, sslopt={'ca_certs': ca}, redirect_limit=0)
    try:
        # Split the nonce so a PTY echo alone cannot pass.
        nonce = secrets.token_hex(12)
        cmd = "test -s /etc/debian_version && printf '%s%s' " + nonce[:12] + ' ' + nonce[12:] + '\n'
        ws.send(json.dumps(dict(type='input', data=cmd)))
        output = ''
        end = time.monotonic() + 4
        while time.monotonic() < end:
            chunk = ws.recv()
            if not chunk:
                break
            output = (output + str(chunk))[-4096:]
            if nonce in output:
                return True
        return False
    finally:
        ws.close(timeout=1)


def sample(args, session, password):
    base = args.controller + '/api/v1'
    row = dict(utc=datetime.now(timezone.utc).isoformat(), controller=False,
               debian=False, gitea=False)
    try:
        # No controller cookies are sent to the service on its separate port.
        res = requests.get(args.gitea + '/api/healthz', verify=args.ca,
                           timeout=4, allow_redirects=False)
        row['gitea'] = res.status_code == 200 and res.json()['status'] == 'pass'
    except (requests.RequestException, KeyError, ValueError, TypeError) as exc:
        row['service_error'] = type(exc).__name__
    try:
        def resources():
            return session.get(base + '/cluster/resources', timeout=4, allow_redirects=False)
        response = resources()
        if response.status_code == 401:
            auth = session.post(base + '/auth/login', json=dict(username='admin', password=password),
                                timeout=4, allow_redirects=False)
            if auth.status_code != 200:
                raise PermissionError('Login failed')
            response = resources()
        if response.status_code != 200:
            row['http'] = response.status_code
            return row
        nodes = response.json()['nodes']
        row['controller'] = True
        matches = [(n, g) for n in nodes for g in n.get('instances') or []
                   if g['name'] == args.debian and g.get('appliance') == 'debian-shell']
        if len(matches) != 1:
            row['shell_error'] = 'Expected one matching Debian service'
            return row
        node, guest = matches[0]
        if node['online']:
            for key in ('disk_free_mb', 'battery_pct', 'temp_c'):
                row[key] = node.get(key)
            if guest['status'] == 'RUNNING':
                row['debian'] = check_shell(base, session, args.ca, node['id'], guest['id'])
    except PermissionError:
        raise
    except (requests.RequestException, websocket.WebSocketException, OSError, KeyError,
            TypeError, ValueError) as exc:
        row['probe_error'] = type(exc).__name__
    return row


def device_state(serial, measure_apk=True):
    """Sample only the requested Android device. Never infer lock from screen power."""
    command = ("dumpsys window policy | grep -E '^ *showing='; "
               "dumpsys battery | grep -E '^ *(AC|USB|Wireless|Dock) powered:'; "
               "cat /proc/sys/kernel/random/boot_id; "
               'pkg=$(pm path de.droidve.app | head -1); echo "$pkg"; pidof de.droidve.app; '
               'apk=${pkg#package:}; stat -c "apk:%d:%i:%s:%Y:%Z" "$apk"')
    if measure_apk:
        command += '; sha256sum "$apk"'
    try:
        raw = subprocess.run(['adb', '-s', serial, 'shell', command], timeout=6,
                             capture_output=True, text=True).stdout
    except (OSError, subprocess.TimeoutExpired):
        return {'device_sample': 'unavailable'}
    lock = re.findall(r'(?m)^ *showing=(true|false)$', raw)
    power = re.findall(r'(?m)^ *(AC|USB|Wireless|Dock) powered: (true|false)$', raw)
    boot = re.search(r'(?m)^([a-f0-9-]{36})$', raw)
    package = re.search(r'(?m)^package:(.+)$', raw)
    pid = re.search(r'(?m)^([0-9]+)$', raw)
    metadata = re.search(r'(?m)^apk:(\d+(?::\d+){4})$', raw)
    digest = re.search(r'(?m)^([a-f0-9]{64})  (.+)$', raw)
    if not metadata or len(lock) != 1 or not power or not boot or not package or not pid:
        return {'device_sample': 'incomplete'}
    import hashlib
    evidence = {}
    if measure_apk:
        evidence['apk_sha256'] = digest[1] if digest and digest[2] == package[1] else None
    return dict(**evidence, apk_stat=metadata[1], locked=lock[0] == 'true', power=[k for k, v in power if v == 'true'],
                boot=boot[1], installation=hashlib.sha256(package[1].encode()).hexdigest(),
                app_pid=int(pid[1]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('controller', type=origin)
    parser.add_argument('gitea', type=origin)
    parser.add_argument('--ca', required=True)
    parser.add_argument('--debian', default='debian-shell')
    parser.add_argument('--password-file', type=Path)
    parser.add_argument('--samples', type=int, default=1)
    parser.add_argument('--interval', type=int, default=60)
    parser.add_argument('--device', help='ADB serial for optional lock, power and restart evidence')
    args = parser.parse_args()
    if args.samples < 1 or args.interval < 10:
        parser.error('Use at least one sample and an interval of at least 10 seconds')
    password = (args.password_file.read_text().strip() if args.password_file
                else getpass.getpass('Controller password: '))
    passed = True
    with requests.Session() as session:
        session.verify = args.ca
        session.trust_env = False
        previous = None
        for index in range(args.samples):
            if previous is not None:
                time.sleep(max(0, args.interval - (time.monotonic() - previous)))
            start = time.monotonic()
            try:
                row = sample(args, session, password)
            except PermissionError:
                parser.exit(2, 'Login failed. Stopping without retrying.\n')
            if args.device:
                row.update(device_state(args.device, index % 60 == 0 or index == args.samples - 1))
            row['elapsed_ms'] = round((time.monotonic() - start) * 1000)
            if previous is not None:
                row['gap_seconds'] = round(start - previous, 2)
            previous = start
            print(json.dumps(row), flush=True)
            passed &= all(row[key] for key in ('controller', 'debian', 'gitea'))
    return 0 if passed else 1


if __name__ == '__main__':
    raise SystemExit(main())
