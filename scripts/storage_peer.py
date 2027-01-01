#!/usr/bin/env python3
"""Export a dedicated disk image on a Mac-mounted volume through DroidVE TLS."""
import argparse
import errno
import getpass
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import threading
import time
from urllib.parse import urlsplit

import requests
import websocket

HEADER_SIZE = 4096

def disk_header(label, size):
    return f"DroidVE disk v1\n{label}\n{size}\n".encode("ascii").ljust(HEADER_SIZE, b"\0")

def inspect_disk(image):
    if not re.fullmatch(r'(SMB|NFS|iSCSI|USB)-[a-f0-9]{32}', image.stem) or image.suffix != '.dve':
        raise ValueError("Choose a disk created with --new")
    if image.is_symlink() or not image.is_file():
        raise ValueError("Only regular disk files are supported")
    with image.open('rb') as f:
        size,extra=divmod(os.fstat(f.fileno()).st_size-HEADER_SIZE, 1<<30)
        if extra or not 1<=size<=256 or f.read(HEADER_SIZE)!=disk_header(image.stem,size):
            raise ValueError("Disk identity or size mismatch")
    return size

def relay(ws, sock):
    stopped = threading.Event()
    failures = []

    def send():
        try:
            while chunk := sock.recv(128 * 1024):
                if stopped.is_set():
                    break
                ws.send_binary(chunk)
        except (OSError, websocket.WebSocketException) as exc:
            if not stopped.is_set():
                failures.append(exc)
        finally:
            # Wake the reader without racing it to close the TLS socket.
            if not stopped.is_set():
                stopped.set()
                ws.abort()
    thread=threading.Thread(target=send, daemon=True)
    thread.start()
    try:
        while packet := ws.recv():
            if not isinstance(packet,bytes):
                break
            sock.sendall(packet)
    except (OSError, websocket.WebSocketException):
        if not stopped.is_set():
            raise
    finally:
        stopped.set()
        try:
            sock.shutdown(socket.SHUT_RDWR)
        except OSError as err:
            if err.errno != errno.ENOTCONN:
                raise
        thread.join(3)
    if failures:
        raise failures[0]

def export(controller,ca,image,session):
    label=image.stem
    size=inspect_disk(image)
    cookie='; '.join(k+'='+v for k,v in session.cookies.items())
    url='wss://'+urlsplit(controller).netloc+'/api/v1/vms/storage/exports/'+label
    with tempfile.TemporaryDirectory(prefix='dve-',dir='/tmp') as tmp:
        path=tmp+'/disk'
        proc=subprocess.Popen(['qemu-nbd','--format=raw','--offset',str(HEADER_SIZE),'--socket',path,'--shared=1',str(image.absolute())])
        try:
            for _ in range(100):
                if os.path.exists(path) or proc.poll() is not None:
                    break
                time.sleep(.05)
            if proc.poll() is not None or not os.path.exists(path):
                raise RuntimeError("qemu-nbd failed to open the image")
            ws=websocket.create_connection(url,suppress_origin=True,cookie=cookie,sslopt={'ca_certs':ca},
                header=['X-DroidVE: 1','X-Disk-GiB: '+str(size)],timeout=15)
            try:
                ws.settimeout(None)
                print("Available:",label,size,"GiB",flush=True)
                if ws.recv()!='connect':
                    raise RuntimeError("No VM connection")
                with socket.socket(socket.AF_UNIX) as sock:
                    sock.connect(path)
                    relay(ws,sock)
            finally:
                ws.close()
        finally:
            if proc.poll() is None:
                proc.terminate()
            proc.wait(timeout=10)

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('controller',help='https://tablet:8443 or prepare for an offline image')
    parser.add_argument('--ca',help='Trusted controller CA certificate')
    parser.add_argument('path',type=Path,help='Existing image, or destination directory with --new')
    parser.add_argument('--new',choices=['USB','SMB','NFS','iSCSI'])
    parser.add_argument('--gib',type=int,default=16)
    args=parser.parse_args()
    controller=args.controller.rstrip('/')
    if controller == "prepare":
        if args.new not in ("SMB","NFS","iSCSI"):
            parser.error("Use prepare --new SMB, NFS or iSCSI")
    else:
        if not args.ca:
            parser.error("Specify --ca for online exports")
        u=urlsplit(controller)
        if u.scheme!='https' or not u.hostname or u.username or u.path or u.query or u.fragment:
            parser.error('Expected an HTTPS controller origin')
        session=requests.Session()
        session.verify=args.ca
        login=session.post(controller+'/api/v1/auth/login',json={'username':'admin','password':getpass.getpass()},timeout=15,allow_redirects=False)
        login.raise_for_status()
        if not session.cookies:
            parser.error('Login failed')
    image=args.path
    if args.new:
        if not image.is_dir() or not 1<=args.gib<=256:
            parser.error('Choose an existing mount directory and 1–256 GiB')
        image=image/(args.new+'-'+secrets.token_hex(16)+'.dve')
        fd=os.open(image,os.O_CREAT|os.O_EXCL|os.O_RDWR,0o600)
        with os.fdopen(fd,'wb') as f:
            f.write(disk_header(image.stem,args.gib))
            f.truncate(HEADER_SIZE+(args.gib<<30))
            os.fsync(fd)
        print('Created',image,flush=True)
    if controller != "prepare":
        try:
            export(controller,args.ca,image,session)
        except (OSError, websocket.WebSocketException, RuntimeError, ValueError) as exc:
            parser.exit(1, f"Storage peer stopped: {exc}. Check the disk before reconnecting.\n")

if __name__=='__main__':
    main()
