"""Stage pinned upstream Java, resources and ARM64 payloads for a single local APK."""
import hashlib
from engines.workspace import adapt_activity
from engines.assistant import build_assistant
from engines.watch_audio import build_watch_audio
import re
import shutil
import subprocess
import sys
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
work, build = map(Path, sys.argv[1:3])
cache = work / 'engines'
app = build / 'combined'
cache.mkdir(exist_ok=True)
shutil.copytree(ROOT / 'android', app)
A = '{http://schemas.android.com/apk/res/android}'
ET.register_namespace('android', A[1:-1])
manifest = ET.parse(app / 'AndroidManifest.xml')
host = manifest.getroot()
package = host.get('package')
application = host.find('application')
for perm in ('FOREGROUND_SERVICE_MEDIA_PLAYBACK', 'FOREGROUND_SERVICE_DATA_SYNC'):
    host.insert(1, ET.Element('uses-permission', {A+'name': 'android.permission.'+perm}))


def verified(file, url, sha):
    if not file.exists():
        tmp = file.with_suffix('.part')
        subprocess.run(['curl', '--proto', '=https', '--proto-redir', '=https', '-fLsS', '--retry', '3', url, '-o', tmp], check=True)
        tmp.replace(file)
    if hashlib.sha256(file.read_bytes()).hexdigest() != sha:
        raise ValueError(f'Checksum mismatch: {file}')


def integrate(repo, version, apkname, srcsha, apksha, key):
    apple = key == 'apple'
    archive = cache / (version+'.tar.gz')
    apk = work / 'vm' / (repo.split('/')[1]+'.apk')
    apk.parent.mkdir(exist_ok=True)
    verified(archive, f'https://codeload.github.com/{repo}/tar.gz/refs/tags/{version}', srcsha)
    verified(apk, f'https://github.com/{repo}/releases/download/{version}/{apkname}', apksha)
    src = build / key
    src.mkdir()
    subprocess.run(['tar', 'xf', archive, '-C', src, '--strip-components=1'], check=True)
    with zipfile.ZipFile(apk) as z:
        for path in z.namelist():
            if path.startswith(('assets/', 'lib/arm64-v8a/')) and not path.endswith('/'):
                if (build/'apk'/path).exists():
                    raise ValueError('Duplicate payload '+path)
                z.extract(path, build/'apk')
    notices = build/'apk/assets/licenses'/key
    notices.mkdir(parents=True)
    for name in ('LICENSE', 'TRADEMARKS.md' if apple else 'ADDITIONAL-TERMS.md'):
        shutil.copy(src/name, notices)
    if apple:
        shutil.copy(src/'app/libs/LICENSES.txt', notices)
        build_assistant(src, build/'apk/assets')
        build_watch_audio(src, build/'apk/assets')
    upstream = ET.parse(src/'app/AndroidManifest.xml').getroot()
    ns = upstream.get('package')
    parent = upstream.find('application')
    # Never add launcher entries, external file handlers or privileged providers.
    for node in parent:
        name = node.get(A+'name','')
        if node.tag not in ('activity','service','provider') or not name.startswith('.'):
            continue
        documents = node.tag == 'provider' and name in ('.IosFiles', '.WindowsDocuments')
        if documents and node.get(A+'permission') != 'android.permission.MANAGE_DOCUMENTS':
            raise ValueError('Document provider requires system-only access')
        if node.tag == 'provider' and not documents and name not in ('.WatchSettings','.LogProvider','.AirDropProvider','.WindowsFiles'):
            continue
        if name in ('.OldAndroid','.SendActivity','.InstallActivity'):
            continue
        for child in list(node):
            if not documents and child.tag in ('intent-filter','meta-data'): node.remove(child)
        node.set(A+'name',ns+name)
        node.set(A+'exported','true' if documents else 'false')
        node.set(A+'process',':watch' if node.get(A+'process')==':watch' else ':'+key)
        if node.tag == 'activity':
            node.set(A+'taskAffinity',package)
            # Apple settings push a new instance for each nested page in the same task.
            node.set(A+'launchMode','standard' if apple and name=='.SettingsActivity' else 'singleTop')
            node.set(A+'documentLaunchMode','never')
            node.attrib.pop(A+'excludeFromRecents',None)
            if name in ('.SetupActivity','.SettingsActivity'):
                node.set(A+'screenOrientation','unspecified')
            node.set(A+'theme',node.get(A+'theme',parent.get(A+'theme')))
            node.set(A+'label','DroidVE · '+key.title())
        if node.tag == 'provider':
            authority = node.get(A+'authorities').replace(ns,package)
            if name == '.IosFiles': authority = package+'.apple.files'
            node.set(A+'authorities',authority)
        application.append(node)

    collisions = {'color':['text_primary','text_secondary']} if apple else {
        'color':['accent','card'],
        'drawable':['ic_launcher','ic_launcher_foreground','ic_launcher_monochrome','ic_notification'],
        'string':'about_site about_source app_name back gpu_title next theme_dark theme_light update_skip update_title'.split()}
    for path in (src/'app/res').glob('*/*'):
        res = path.parent.name
        kind = res.split('-')[0]
        # Base resources are English. Keep API and night mode qualifiers.
        if re.match(r'^values-(?:[a-z]{2}(?:-|$)|b[+])',res):
            continue
        dest = app/'res'/res
        dest.mkdir(exist_ok=True)
        prefix = key+'_' if kind=='values' or path.stem in collisions.get(kind,[]) else ''
        target=dest/(prefix+path.name)
        if target.exists(): raise ValueError(target)
        if path.suffix!='.xml':
            shutil.copy(path,target)
            continue
        text=path.read_text()
        for typ,names in collisions.items():
            for n in names:
                text=re.sub(r'(@'+typ+'/'+n+r')\b','@'+typ+'/'+key+'_'+n,text)
                text=re.sub(r'(<'+typ+r'\s+name=")'+n+'"',r'\g<1>'+key+'_'+n+'"',text)
        if kind == 'values':
            # Keep engine attribution and the real guest-side Assistant name intact.
            for title in ('welcome_title', 'language_title', 'app_name', 'battery_off',
                          'battery_warn_body', 'vendor_hint', 'firmware_body', 'first_boot_body',
                          'first_boot_body_mac', 'settings_language_note', 'settings_background_audio_detail',
                          'bluetooth_permission_off', 'camera_permission_off', 'cellular_status_denied',
                          'companion_pip_failed', 'location_denied', 'ipa_no_ios'):
                text = re.sub(r'(<string name="'+title+r'">)(.*?)(</string>)',
                              lambda m: m[1]+m[2].replace('iDroid','DroidVE').replace('PocketNT','DroidVE')+m[3],text)
            if apple:
                for keyName,caption in {
                    'settings_shutdown_all':'Shut down Apple guests',
                    'settings_shutdown_all_detail':'Stop all Apple guests running in DroidVE.',
                    'settings_shutdown_all_confirm':'Shut down Apple guests?',
                    'settings_shutdown_all_confirm_detail':'Running Apple guests will stop. Installed apps and data will remain.',
                    'helper_install_pad':'Install iDroid Assistant for clipboard and file sharing inside iPadOS?',
                    'share_detail_pad':'Manage the iPad clipboard and file sharing helper',
                    'share_pending':'Installing the assistant in the guest.'
                }.items():
                    text=re.sub(r'(<string name="'+keyName+'">).*?(</string>)',
                                lambda m:m[1]+caption+m[2],text)
        if kind=='drawable' and path.stem.startswith('ic_launcher'):
            text=(ROOT/'android/res/drawable/ic_launcher.xml').read_text()
        if path.name=='colors.xml':
            for old,new in {'#FF3DDC84':'#FF80CAFA','#FF1E8E5A':'#FF116697',
                            '#FF000000':'#FF102636','#FF1C1C1E':'#FF1B3447',
                            '#FF111113':'#FF183349','#FFF2F2F4':'#FFE9F0F6',
                            '#0067C0':'#116697','#0C2B68':'#1B3447'}.items():
                text=text.replace(old,new)
        if kind=='values' and not apple:
            text=text.replace('Run Windows on Arm programs on your phone. Which language should Windows have?', 'Choose the language for this Windows guest.')
            text=text.replace('>PocketNT</string>', '>DroidVE</string>')
            text=re.sub(r'(<string name="language_title">).*?(</string>)',r'\g<1>Windows 11 · ARM64\2',text)
        target.write_text(text)
    for path in (src/'app/src').rglob('*.java'):
        dest=app/'src'/path.relative_to(src/'app/src')
        dest.parent.mkdir(parents=True,exist_ok=True)
        text=path.read_text()
        for typ,names in collisions.items():
            for n in names:
                text=re.sub(r'(?<!android\.)\bR\.'+typ+r'\.'+n+r'\b','R.'+typ+'.'+key+'_'+n,text)
        text=text.replace('context().getFilesDir()', 'EngineHome.files(context())')
        text=re.sub(r'\b(\w+)\.getFilesDir\(\)',r'EngineHome.files(\1)',text)
        text=text.replace('this, getFilesDir()', 'this, EngineHome.files(this)')
        if 'getFilesDir(' in text: raise ValueError(path)
        text=text.replace('/files/watch','/files/apple/watch')
        if path.name=='IosFiles.java':
            text=text.replace('"dev.idroid.panel.files"','"'+package+'.apple.files"')
        for suffix in ('watchsettings','logs','airdrop'):
            text=text.replace('"'+ns+'.'+suffix+'"','"'+package+'.'+suffix+'"')
        # Update the combined application as a unit. Standalone version checks are misleading.
        text=text.replace('UpdateCheck.onLaunch(this);', '')
        if path.name=='UpdateCheck.java':
            text=re.sub(r'(static void check\(Context c, Result result\) \{).*?\n    }',
                        r'\1 result.done(null, "Update via DroidVE"); }',text,flags=re.S)
        if path.name=='Updates.java':
            text=re.sub(r'(static void look\(Activity a\) \{).*?\n    }',r'\1 }',text,flags=re.S)
            text=re.sub(r'(static void lookNow\(Activity a\) \{).*?\n    }',
                        r'\1 Toast.makeText(a, "Update via DroidVE", Toast.LENGTH_SHORT).show(); }',text,flags=re.S)
        text=text.replace('animation.draw(c, screen.centerX(), cy, unit, t);',
                          'android.graphics.Paint mark = new android.graphics.Paint(1); mark.setColor(0xffffffff); mark.setTextSize(42); mark.setTextAlign(android.graphics.Paint.Align.CENTER); c.drawText("DroidVE",screen.centerX(),screen.centerY(),mark);')
        text=text.replace('robot(canvas, moves ? t : END, getWidth() / unit, getHeight() / unit);','')
        dest.write_text(adapt_activity(text,path.name,apple))
    home=app/'src'/ns.replace('.','/')/'EngineHome.java'
    home.write_text('package '+ns+';\n'+"""
final class EngineHome {
    static java.io.File files(android.content.Context context) {
        java.io.File dir = new java.io.File(context.getFilesDir(), "%s");
        if (!dir.mkdirs() && !dir.isDirectory()) throw new IllegalStateException("Guest directory unavailable");
        return dir;
    }
}
""" % key)


integrate('tiann/iDroid','v0.14.1','iDroid-v0.14.1.apk',
          'efcf2277d9ed55608e2b4399152c133326b4fbca24f1cecff255dcb266eb4754',
          '9ba070c3219b84fbe05c4b816082b4c075cf97fd69239fcdcf19f40a0f522732','apple')
integrate('everettjf/PocketNT','v0.3.1','PocketNT-0.3.1.apk',
          '1a0eaf29cd45c364b8aa5ed376656c61638088b71ceed4bea7f40612023ce534',
          '28aeab8a30e9c9ba6a70acf99d901b37c48753729af05cb7f104d1a99f62ce23','windows')
# Rebuild the pinned PocketNT mixer with the same playback bridge as the Apple engine.
sound = build/'windows/driver/sound'
shutil.copy(ROOT/'scripts/engines/windows_audio.hpp',sound)
mixer = sound/'main.cpp'
source = mixer.read_text()
for anchor, addition in [
    ('#include "../common/sound.hpp"', '#include "windows_audio.hpp"'),
    ('g_shared->peak[c] = std::bit_cast<uint32_t>(peak[c]);', '    dve::playback(out, n);'),
    ('if (plays) last_out = now;', '        if (plays) dve::connect_audio(now);')
]:
    if source.count(anchor) != 1:
        raise ValueError('Unexpected PocketNT mixer source')
    source = source.replace(anchor, anchor+'\n'+addition)
mixer.write_text(source)
shutil.copy(ROOT/'scripts/engines/AppleEntry.java', app/'src/dev/idroid/panel')
ET.SubElement(application,'activity', {
    A+'name':'dev.idroid.panel.AppleEntry', A+'process':':apple',
    A+'exported':'false', A+'theme':'@style/Theme.DroidVE.Switch',
    A+'taskAffinity':package})
manifest.write(app/'AndroidManifest.xml',encoding='utf-8',xml_declaration=True)

sdk = cache/'sdk.zip'
verified(sdk,'https://dl.google.com/android/repository/platform-37.0_r02.zip',
         '840b23e827f96e64aea4c89a1194aac3dc5f6bad37edb231c5c795d890330e8d')
with zipfile.ZipFile(sdk) as z:
    jar, = [name for name in z.namelist() if name.endswith('/android.jar')]
    (cache/'android.jar').write_bytes(z.read(jar))
