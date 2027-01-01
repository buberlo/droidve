"""Build the iPhone and iPad clipboard helper from the pinned guest sources."""
import plistlib
import subprocess


def build_assistant(src, payload):
    main = src / 'guest/share/main.m'
    code = main.read_text()
    guard = 'if (UIDevice.currentDevice.userInterfaceIdiom == UIUserInterfaceIdiomPhone) {'
    if code.count(guard) != 1 or code.count('startClipboard(clipboard);') != 1:
        raise ValueError('Check the clipboard entry point in the pinned guest helper')
    main.write_text(code.replace(guard, '''if (UIDevice.currentDevice.userInterfaceIdiom == UIUserInterfaceIdiomPhone ||
      UIDevice.currentDevice.userInterfaceIdiom == UIUserInterfaceIdiomPad) {''').replace(
        'Transfer text from the Android clipboard menu', 'Use the clipboard controls in DroidVE'))
    app = (payload / 'share/Payload/Install.app').resolve()
    info = app / 'Info.plist'
    metadata = plistlib.loads(info.read_bytes())
    metadata['DroidVEPadClipboard'] = True
    info.write_bytes(plistlib.dumps(metadata))
    # Preserve the signed share and folder extensions. Only the main executable changes.
    cmd = ['xcrun', '--sdk', 'iphoneos', 'clang', '-arch', 'arm64', '-miphoneos-version-min=16.0',
           '-O1', '-Wall', '-fobjc-arc', '-larchive', 'guest/share/main.m',
           'guest/share/Preview.m', 'guest/clipboard/main.m', '-o', str(app / 'Install')]
    for framework in ('Foundation', 'UIKit', 'UniformTypeIdentifiers', 'ImageIO',
                      'CoreGraphics', 'QuartzCore', 'FileProvider'):
        cmd.extend(['-framework', framework])
    subprocess.run(cmd, check=True, cwd=src)
    subprocess.run(['codesign', '-f', '-s', '-', '--entitlements',
                    'guest/share/Folder.entitlements', app], check=True, cwd=src)
    subprocess.run(['codesign', '--verify', '--strict', app], check=True)
