#!/usr/bin/env python3
"""Opt-in Linux and Windows guest file and clipboard exchange. Run as the desktop user."""
import json, os, re, shutil, stat, subprocess, time
from pathlib import Path

root = Path.home() / "DroidVE Exchange"

windows = os.name == "nt"
port = r"\\.\Global\org.droidve.exchange" if windows else "/dev/virtio-ports/org.droidve.exchange"

def open_source(path):
    if not windows:
        return os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb")
    # Open a reparse point itself. Never follow it outside the exchange folder.
    import ctypes
    from ctypes import wintypes
    import msvcrt
    create = ctypes.WinDLL("kernel32", use_last_error=True).CreateFileW
    create.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD, wintypes.LPVOID,
                       wintypes.DWORD, wintypes.DWORD, wintypes.HANDLE]
    create.restype = wintypes.HANDLE
    handle = create(str(path), 0x80000000, 1, None, 3, 0x00200000, None)
    if handle == wintypes.HANDLE(-1).value:
        raise ctypes.WinError(ctypes.get_last_error())
    try:
        fd = msvcrt.open_osfhandle(handle, os.O_RDONLY | os.O_BINARY)
    except OSError:
        ctypes.windll.kernel32.CloseHandle(wintypes.HANDLE(handle))
        raise
    source = os.fdopen(fd, "rb")
    if os.fstat(fd).st_file_attributes & stat.FILE_ATTRIBUTE_REPARSE_POINT:
        source.close()
        raise ValueError
    return source

def clipboard_command(read):
    if windows:
        # Only constant commands are passed to PowerShell. Text goes over stdin.
        exe = Path(os.environ["SystemRoot"]) / "System32/WindowsPowerShell/v1.0/powershell.exe"
        setup = ("$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; "
                 "[Console]::InputEncoding=[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); ")
        action = ("[Console]::Write([Windows.Forms.Clipboard]::GetText())" if read else
                  "$v=[Console]::In.ReadToEnd(); if($v.Length){[Windows.Forms.Clipboard]::SetText($v)}"
                  "else{[Windows.Forms.Clipboard]::Clear()}")
        return [str(exe), "-NoProfile", "-NonInteractive", "-STA", "-Command", setup + action]
    if os.getenv("WAYLAND_DISPLAY"):
        return ["wl-paste","--no-newline"] if read else ["wl-copy"]
    return ["xclip","-selection","clipboard","-out" if read else "-in"]

def exact(stream, count):
    while count:
        data=stream.read(min(65536,count))
        if not data:
            raise EOFError
        count-=len(data)
        yield data

def serve(dev):
    line = dev.readline(2048)
    if not line:
        raise EOFError
    request = json.loads(line)
    op, name, size = request["Action"], request["Name"], request["Size"]
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]{0,149}",name) or not 0<=size<=256<<20:
        raise ValueError
    if windows and (name.endswith(".") or re.match(r"(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)", name)):
        raise ValueError
    path=root/name
    if op=="send":
        with path.open("xb") as out:
            try:
                dev.write(b"0\n")
                for data in exact(dev,size):
                    out.write(data)
                out.flush()
                os.fsync(out.fileno())
            except Exception:
                path.unlink(missing_ok=True)
                raise
        dev.write(f"{size}\n".encode())
    elif op=="receive":
        with open_source(path) as source:
            info=os.fstat(source.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_size>256<<20:
                raise ValueError
            dev.write(f"{info.st_size}\n".encode())
            for data in exact(source,info.st_size):
                dev.write(data)
    elif op in ("copy","paste") and size<=1<<20:
        read=op=="copy"
        cmd=clipboard_command(read)
        if not shutil.which(cmd[0]):
            raise ValueError
        if read:
            text=subprocess.check_output(cmd,timeout=4)
            if len(text)>1<<20:
                raise ValueError
            dev.write(f"{len(text)}\n".encode()+text)
        else:
            dev.write(b"0\n")
            subprocess.run(cmd,input=b"".join(exact(dev,size)),check=True,timeout=5)
            dev.write(f"{size}\n".encode())
    else:
        raise ValueError

class Port:
    def __init__(self, raw):
        self.raw = raw
        self.read = raw.read
        self.readline = raw.readline

    def write(self, data):
        view = memoryview(data)
        while view:
            n = self.raw.write(view)
            if not n:
                raise EOFError
            view = view[n:]

if __name__ == "__main__":
    root.mkdir(mode=0o700, exist_ok=True)
    if root.is_symlink() or getattr(root, "is_junction", lambda: False)():
        raise SystemExit("Exchange folder cannot be a link or junction")
    with open(port, "r+b", buffering=0) as raw:
        while True:
            try:
                serve(Port(raw))
            except EOFError:
                time.sleep(.25)
            except (OSError,ValueError,TypeError,subprocess.SubprocessError,KeyError):
                try:
                    Port(raw).write(b"-1\n")
                except (OSError, EOFError):
                    pass
                time.sleep(.25)
