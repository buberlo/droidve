"""Reject incomplete builds or a second app bundled as an installer."""
import sys
import hashlib
from prepare_droidx import KERNEL
import plistlib
import xml.etree.ElementTree as ET
from zipfile import ZipFile

apk, manifest = sys.argv[1:]
root = ET.parse(manifest).getroot()
attr = '{http://schemas.android.com/apk/res/android}'
if root.get('package') != 'de.droidve.app':
    raise SystemExit('Unexpected host application')
if 'android.permission.VIBRATE' not in {p.get(attr+'name') for p in root.findall('uses-permission')}:
    raise SystemExit('Apple guest haptics require VIBRATE, including cancellation')
activities = {a.get(attr+'name'): a for a in root.findall('application/activity')}
modules = {'dev.idroid.panel.AppleEntry': ':apple', 'dev.idroid.panel.MainActivity': ':apple',
           'dev.idroid.panel.SettingsActivity': ':apple',
           'com.pocketnt.app.MainActivity': ':windows'}
if activities['dev.idroid.panel.SettingsActivity'].get(attr+'launchMode','standard') != 'standard':
    raise SystemExit('Nested Apple settings pages require standard launch mode')
for name, activity in activities.items():
    if name.startswith(('com.pocketnt.', 'dev.idroid.')):
        if activity.get(attr+'taskAffinity') != root.get('package') or activity.get(attr+'documentLaunchMode','never')!='never':
            raise SystemExit('Separate task declared by '+name)
with ZipFile(apk) as archive:
    for name, digest in KERNEL.items():
        binary = archive.read(f'lib/arm64-v8a/libdveuml_{name}.so')
        if hashlib.sha256(binary).hexdigest() != digest:
            raise SystemExit('Unexpected ARM64 UML ' + name)
    for notice in ('GPL-2.0.txt', 'sources.json'):
        if not archive.read('assets/licenses/uml/' + notice):
            raise SystemExit('Missing UML notice ' + notice)
    permissions = {p.get(attr+'name') for p in root.findall('uses-permission')}
    for permission in ('MANAGE_VIRTUAL_MACHINE', 'USE_CUSTOM_VIRTUAL_MACHINE'):
        if 'android.permission.' + permission not in permissions:
            raise SystemExit('Missing Android VM permission: ' + permission)
    so = archive.read('lib/arm64-v8a/libdveprobe.so')
    if so[:5] != b'\x7fELF\x02' or so[18:20] != b'\xb7\x00' or b'AVmPayload_main\0' not in so:
        raise SystemExit('Invalid ARM64 Microdroid payload')
    if 'assets/microdroid.bin' in archive.namelist():
        raise SystemExit('Unexpected second AVF payload archive')
    vm_root = 'assets/qemu/'
    if vm_root+'links' not in archive.namelist():
        raise SystemExit('Missing VM runtime. Run python3 scripts/prepare_vm.py before building.')
    links = dict(line.split() for line in archive.read(vm_root+'links').decode().splitlines())
    systems = {key for key in links if key.startswith('qemu-system-')}
    library = 'lib/arm64-v8a/'
    if systems != {'qemu-system-aarch64'} or any(
            n.startswith(library+'libvm_qemu-system-') and n != library+'libvm_qemu-system-aarch64.so'
            for n in archive.namelist()):
        raise SystemExit('Expected only the ARM64 system runtime. Rerun python3 scripts/prepare_vm.py.')
    for required in ['qemu-system-aarch64','swtpm','libswtpm_libtpms.so']:
        if links.get(required) != 'libvm_'+required+'.so':
            raise SystemExit('Missing system runtime link for '+required)
    for entry in [library+binary for binary in links.values()] + [
            vm_root+firmware for firmware in ('edk2-aarch64-code.fd','AAVMF_CODE.secboot.fd','AAVMF_VARS.ms.fd')]:
        if entry not in archive.namelist() or not archive.getinfo(entry).file_size:
            raise SystemExit('Missing or empty VM dependency '+entry)
    watch_audio = 'assets/audio-watch/iDroidAudio.driver/'
    if plistlib.loads(archive.read(watch_audio+'Info.plist')).get('CFBundleSupportedPlatforms') != ['WatchOS']:
        raise SystemExit('Missing watchOS audio driver metadata')
    if not archive.read(watch_audio+'iDroidAudio').startswith(bytes.fromhex('cffaedfe0c000001')):
        raise SystemExit('Missing ARM64 watchOS audio driver')
    helper = 'assets/share/Payload/Install.app/'
    meta = plistlib.loads(archive.read(helper + 'Info.plist'))
    if meta.get('DroidVEPadClipboard') is not True or meta.get('CFBundleIdentifier') != 'dev.idroid.install':
        raise SystemExit('Missing tablet clipboard helper')
    if not archive.read(helper + 'Install').startswith(bytes.fromhex('cffaedfe0c000001')):
        raise SystemExit('Expected an ARM64 Mach-O guest helper')
    if any(n.lower().endswith('.apk') for n in archive.namelist()):
        raise SystemExit('Nested installer detected')
    for lib in ('ikernel', 'pocketnt', 'pntsound', 'droidve_runtime', 'droidve_core'):
        if not archive.read('lib/arm64-v8a/lib'+lib+'.so').startswith(b'\x7fELF'):
            raise SystemExit('Missing native module '+lib)
    dex = [archive.read(n) for n in archive.namelist() if n.startswith('classes') and n.endswith('.dex')]
    for cls in ('ProtectedGuest', 'ProtectedGuest$Api', 'ProtectedGuest$Boot'):
        if not any(('Lde/droidve/app/'+cls+';').encode() in data for data in dex):
            raise SystemExit('Missing Android VM launcher class '+cls)
    for name, process in modules.items():
        activity = activities[name]
        if activity.get(attr+'exported') != 'false' or activity.get(attr+'process') != process:
            raise SystemExit('Invalid module registration '+name)
        descriptor = ('L'+name.replace('.', '/')+';').encode()
        if not any(descriptor in data for data in dex):
            raise SystemExit('Missing module '+name)
print('Verified Microdroid, ARM64 UML, Linux, Apple and Windows modules in one DroidVE APK')
