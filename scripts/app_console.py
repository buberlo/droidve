#!/usr/bin/env python3
"""Explicit, short-lived USB browser console for a foreground Android runtime."""
import argparse
import json
import hashlib
import re
import secrets
import struct
import subprocess
import time
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

EMBEDDED = {"apple": "dev.idroid.panel.", "windows": "com.pocketnt.app."}
KEYS = {"Enter":66, "Backspace":67, "Tab":61, "Escape":111, "ArrowUp":19,
        "ArrowDown":20, "ArrowLeft":21, "ArrowRight":22, " ":62, "Back":4}

MAX_FILE = 16 << 20
FILENAME = re.compile(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}")

class Desktop:
    def __init__(self, app, serial=None, files=None):
        self.files = files
        if files:
            allowed = ("windows",) if app=="windows" else ("ios", "ipados", "macos")
            if files not in allowed:
                raise ValueError("File target must match the runtime")
            self.target = files
        self.package = "de.droidve.app"
        self.component = self.package+"/"+EMBEDDED[app]
        self.device = ["adb", "-s", serial] if serial else ["adb", "-d"]
        self.size = None

    def adb(self, *args):
        return subprocess.check_output(self.device + list(args), timeout=10)

    def check(self):
        state = self.adb("shell","dumpsys window | grep mCurrentFocus").decode()
        if " "+self.component not in state:
            self.size = None
            raise ValueError("Selected app is not in the foreground")

    def exchange(self, action, name, data):
        if not self.files or not FILENAME.fullmatch(name) or action not in ("list","put","get"):
            raise ValueError("Invalid transfer")
        self.check()
        apk = self.adb("shell","pm","path","de.droidve.app").decode().splitlines()[0]
        if not re.fullmatch(r"package:/data/app/[a-zA-Z0-9_=~/.-]+/base.apk", apk):
            raise ValueError("DroidVE APK unavailable")
        core = apk[8:-8] + "lib/arm64/libdroidve_core.so"
        result = subprocess.run(self.device+["shell","-T","run-as",self.package,core,
                                "usb-exchange",self.target,action,name], input=data,
                                capture_output=True, timeout=45, check=True).stdout
        self.check()
        if action=="put" and result!=hashlib.sha256(data).hexdigest().encode():
            raise ValueError("Transfer failed")
        return result

    def frame(self):
        self.check()
        data = self.adb("exec-out", "screencap", "-p")
        self.check()
        if not data.startswith(b"\x89PNG\r\n\x1a\n") or len(data)<24:
            raise ValueError("No display")
        self.size = struct.unpack(">II", data[16:24])
        return data

    def send(self, event):
        if not self.size:
            raise ValueError("No frame")
        if "key" in event:
            key = event["key"]
            if key in KEYS:
                args = ["keyevent", str(KEYS[key])]
            elif len(key)==1 and key.isascii() and key.isalnum():
                args = ["text", key]
            else:
                raise ValueError("Unsupported key")
        else:
            points = event["points"]
            if len(points)!=4 or not all(type(v) is int and 0<=v<self.size[i%2] for i,v in enumerate(points)):
                raise ValueError("Invalid coordinates")
            x,y,a,b = map(str,points)
            args = ["tap",x,y] if x==a and y==b else ["swipe",x,y,a,b,"350"]
        self.check()
        self.adb("shell","input",*args)

def console(desktop):
    token = secrets.token_urlsafe(32)
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def respond(self, mime, body):
            self.send_response(200)
            self.send_header("Content-Type",mime)
            self.send_header("Content-Length",str(len(body)))
            self.send_header("Cache-Control","no-store")
            self.send_header("Content-Security-Policy","default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src blob:; frame-ancestors 'none'")
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            if self.headers.get("Host")!=self.server.authority or self.path!="/":
                return self.send_error(404)
            self.respond("text/html; charset=utf-8",Path(__file__).with_suffix(".html").read_bytes())

        def do_POST(self):
            if (self.headers.get("Host")!=self.server.authority or
                self.headers.get("Origin")!="http://"+self.server.authority or
                not secrets.compare_digest(self.headers.get("X-Console","").encode(),token.encode())):
                return self.send_error(403)
            try:
                if self.path=="/frame":
                    return self.respond("image/png",desktop.frame())
                length=int(self.headers.get("Content-Length","0"))
                if self.path=="/options":
                    return self.respond("application/json", json.dumps({"files":desktop.files}).encode())
                if self.path in ("/list","/get","/put"):
                    action=self.path[1:]
                    if not 0<=length<=MAX_FILE or (action!="put" and length):
                        return self.send_error(400)
                    data=self.rfile.read(length)
                    if len(data)!=length:
                        return self.send_error(400)
                    result=desktop.exchange(action,self.headers.get("X-Name","list"),data)
                    return self.respond("application/octet-stream",result)
                if self.path!="/input" or not 0<length<=512:
                    return self.send_error(400)
                desktop.send(json.loads(self.rfile.read(length)))
                self.respond("text/plain",b"OK")
            except (BrokenPipeError, ConnectionResetError):
                return
            except (TypeError, ValueError, KeyError, subprocess.SubprocessError):
                self.send_error(409)
    server=ThreadingHTTPServer(("127.0.0.1",0),Handler)
    server.authority="127.0.0.1:"+str(server.server_port)
    return server,"http://"+server.authority+"/#"+token

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app",choices=EMBEDDED)
    parser.add_argument("--serial")
    parser.add_argument("--files", choices=["ios","ipados","macos","windows"],
                        help="Enable exchange in the selected guest's DroidVE folder for this session")
    args=parser.parse_args()
    desktop=Desktop(args.app,args.serial,args.files)
    server,url=console(desktop)
    with server:
        webbrowser.open(url)
        print("USB desktop open for 30 minutes. Press Ctrl+C to disconnect.")
        server.timeout=1
        end=time.monotonic()+1800
        while time.monotonic()<end:
            server.handle_request()
