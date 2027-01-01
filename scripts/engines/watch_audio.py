"""Compile the pinned guest audio HAL plug-in for the watchOS loader."""
import plistlib
import subprocess
from pathlib import Path


def build_watch_audio(src, payload):
    plugin = (payload / 'audio-watch/iDroidAudio.driver').resolve()
    plugin.mkdir(parents=True)
    metadata = plistlib.loads((src / 'guest/audio/Info.plist').read_bytes())
    metadata['CFBundleSupportedPlatforms'] = ['WatchOS']
    (plugin / 'Info.plist').write_bytes(plistlib.dumps(metadata))
    # HAL declarations are shipped in the Mac SDK. Resolve all other includes
    # and link the actual bundle with the watchOS SDK.
    include = (src / 'watch-headers').resolve()
    (include / 'CoreAudio').mkdir(parents=True)
    sdk = subprocess.check_output(['xcrun', '--sdk', 'macosx', '--show-sdk-path'], text=True).strip()
    headers = Path(sdk) / 'System/Library/Frameworks/CoreAudio.framework/Headers'
    for name in ('AudioServerPlugIn.h', 'AudioHardwareBase.h'):
        (include / 'CoreAudio' / name).symlink_to(headers / name)
    binary = plugin / 'iDroidAudio'
    subprocess.run(['xcrun', '--sdk', 'watchos', 'clang', '-target', 'arm64e-apple-watchos27.0',
                    '-idirafter', include, '-O1', '-Wall', '-Wno-unused-parameter', '-bundle',
                    '-framework', 'CoreFoundation', '-framework', 'CoreAudio', '-lobjc',
                    'guest/audio/idroid_audio.c', '-o', binary], check=True, cwd=src)
    subprocess.run(['codesign', '-f', '-s', '-', binary], check=True)
    subprocess.run(['codesign', '--verify', '--strict', binary], check=True)
