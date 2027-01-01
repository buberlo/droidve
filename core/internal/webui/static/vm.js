const dialog=document.createElement('dialog');
dialog.id='vm-manager';
dialog.innerHTML=`
<header><b>Guest configuration</b><button id="vm-close">Close</button></header>
<section id="vm-panel">
<div id="guest-goal" role="group" aria-label="Guest type">
<button type="button" data-kind="service"><strong>Linux service</strong><span>Host a service or run a shell in the background.</span><small>Manage from any browser</small></button>
<button type="button" data-kind="session"><strong>Interactive session</strong><span>Use Windows apps or an Apple system.</span><small>Share from the tablet</small></button>
<button type="button" data-kind="vm"><strong>ISO virtual machine</strong><span>Boot an installer with its own kernel.</span><small id="guest-kvm">Checking KVM…</small></button>
</div>
<h3 id="guest-step">Choose a template</h3>
<div id="vm-profile">
<label id="guest-template">Template<select id="service-template"><option value="">Custom Linux</option></select></label>
<label id="system-choice">System<select id="vm-system" aria-label="Operating system">
<option value="rootfs">Linux · ARM64 native</option><option value="linux">Linux · ISO</option>
<option>Windows XP</option><option>Windows 7</option><option>Windows 10</option>
<option>Windows 11 ARM64</option><option>Windows 11 x64</option><option>Windows 11 apps</option>
<option value="nt-scratch">DroidVE NT · Desktop</option><option>iOS</option><option>iPadOS</option><option>macOS</option><option>watchOS</option><option>tvOS</option>
</select></label>
<details id="guest-engine"><summary>Runtime options</summary><select id="vm-runtime" aria-label="Runtime"></select></details>
<span id="vm-advice"></span></div>
<div id="vm-native" hidden>
<details id="win-check" hidden>
<summary>Check a Windows app before setup</summary>
<p>Choose an .exe to inspect its CPU type on this device. The file stays here and does not run. This check cannot guarantee compatibility.</p>
<input type="file" id="win-exe" accept=".exe"><p id="win-result" role="status"></p>
<small>Prefer ARM64 when available. On a RedMagic Astra, the same 32 MiB SHA-256 test took 31 ms on ARM64, 235 ms on x64 and 581 ms on x86 in PocketNT. One run per build. These times exclude startup.</small>
</details>
<div id="session-guide" hidden><strong>Continue on the tablet</strong><ol><li></li>
<li>Open the guest console and select <b>Share</b>.</li>
<li>Choose <b>Connect</b> in the browser inventory.</li></ol></div>
<p id="session-trust" hidden>Only run trusted software. Built-in guests share DroidVE’s permissions and private storage.</p>
<a id="vm-launch">Open on tablet</a>
<a hidden id="vm-apple-settings" href="/launch/apple-settings">Apple guest settings</a>
<a hidden id="vm-win-file" href="/launch/windows-file">Open a trusted .exe</a></div>
<section hidden id="nt-panel">
<div class="nt-bar"><strong>DroidVE NT</strong><span role="status" id="nt-status">Stopped</span><button type="button" id="nt-expand">Full screen</button><button type="button" id="nt-open">Start desktop</button></div>
<div id="nt-desk">
<svg id="nt-wall" viewBox="0 0 1400 800" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
<defs>
<linearGradient id="nt-sky" x2="0.8" y2="1"><stop stop-color="#dfedff"/><stop offset="1" stop-color="#83bef7"/></linearGradient>
<linearGradient id="nt-wave" x1="0" x2=".7" y2=".8"><stop stop-color="#acecff"/><stop offset=".23" stop-color="#39baff"/><stop offset=".5" stop-color="#105cea"/><stop offset=".78" stop-color="#11249e"/><stop offset="1" stop-color="#051168"/></linearGradient>
<linearGradient id="nt-crest" x2=".3" y2="1"><stop stop-color="#c1f3ff"/><stop offset=".12" stop-color="#3aabff"/><stop offset=".47" stop-color="#166fed"/><stop offset=".84" stop-color="#192cc1"/><stop offset="1" stop-color="#080978"/></linearGradient>
</defs>
<rect width="1400" height="800" fill="url(#nt-sky)"/>
<g id="nt-folds"></g></svg>
<div id="nt-work">
<div id="nt-shortcuts"></div>
<div class="nt-window" id="nt-note" hidden>
<div class="nt-title"><i class="ni-note"></i><span>Untitled — Notepad</span></div>
<div class="nt-tools"><button id="nt-save">Save</button><button id="nt-restore">Restore saved text</button><button id="nt-select">Select all</button><button id="nt-wrap" aria-pressed="true">Word wrap</button></div>
<textarea id="nt-text" placeholder="Write a temporary note…" aria-label="Notepad text" spellcheck="false"></textarea>
<div class="nt-foot"><span id="nt-caret"></span><span id="nt-size"></span><span>UTF-8</span></div>
</div>
<div class="nt-window" id="nt-tasks" hidden>
<div class="nt-title"><i class="ni-tasks"></i><span>Task Manager</span></div>
<div class="nt-body"><strong>Processes</strong><p>Android host · ARM64</p>
<div class="nt-row"><b>Name</b><b>PID</b><b>Status</b></div>
<div class="nt-row"><span>NT worker</span><span id="nt-pid">—</span><span id="nt-health">Stopped</span></div>
<p id="nt-store">No saved note</p><button id="nt-end">End session</button></div>
</div>
<div class="nt-window" id="nt-prefs" hidden>
<div class="nt-title"><i class="ni-prefs"></i><span>Settings</span></div>
<div class="nt-body"><strong>Personalization</strong><p>Choose your background</p>
<div id="nt-colors"><button data-hue="0">Ocean</button><button data-hue="64">Iris</button><button data-hue="-55">Jade</button></div>
<p>Notepad text size</p><input type="range" min="12" max="28" value="16" id="nt-font" aria-label="Text size"></div>
</div>
<div class="nt-window" id="nt-windows" hidden>
<div class="nt-title"><i class="ni-windows"></i><span>Windows apps</span></div>
<div class="nt-body"><strong>PocketNT</strong>
<p id="nt-win-status" role="status">Checking setup…</p>
<p id="nt-win-help"></p>
<div class="nt-tools"><a id="nt-win-open" hidden href="/launch/pocketnt">Open PocketNT</a><a id="nt-win-file" hidden href="/launch/windows-file">Open a trusted .exe</a><button type="button" id="nt-win-connect" hidden>Connect to shared screen</button></div>
<hr><b>Check compatibility</b>
<p>Inspect an .exe here. The file stays on this device and does not run.</p>
<input id="nt-exe" type="file" accept=".exe"><p id="nt-exe-result" role="status"></p>
<small>Only run software you trust. PocketNT shares DroidVE’s Android permissions and private storage.</small></div>
</div>
<div id="nt-menu" hidden><input id="nt-search" placeholder="Search apps" aria-label="Search apps"><strong>Pinned</strong><div id="nt-pins"></div><div class="nt-user">DroidVE NT<button id="nt-power">End session</button></div></div>
</div>
<div id="nt-taskbar"><button id="nt-start" aria-label="Start menu"><i class="ni-start"></i></button><time id="nt-clock"></time></div>
</div>
<div class="nt-warning">Temporary session · Closing, switching systems or five minutes without Save or Restore deletes the saved copy.</div>
</section>
<div id="vm-install">
<div id="vm-kvm"><span role="status"></span> <button type="button" hidden id="vm-use-native"></button></div>
<div id="board-check" hidden><button type="button" id="board-test">Test Windows 11 hardware</button>
<p role="status" id="board-result">Checks KVM, UEFI and TPM with a temporary paused VM. No ISO required.</p></div>
<h3>Installation media</h3>
<button type="button" id="browse-images">Image Store</button>
<div id="iso-library"><label>Boot ISO<select form="vm-form" name="ISO" required></select></label>
<button id="vm-remove-media">Remove selected ISO</button></div>
<p id="iso-details"></p>
<a hidden id="vm-manufacturer">Microsoft · Download ISO</a>
<div id="vm-catalog"><select id="vm-source">
<option value="">Catalog or public HTTPS URL</option>
<option>Debian 13.8 · ARM64 · 703 MiB</option><option>Alpine 3.25 · x86 · 51 MiB</option><option>Alpine 3.25 · x64 · 68 MiB</option>
<option>Alpine 3.25 · ARM64 · 102 MiB</option>
</select>
<input type="url" id="vm-url" placeholder="https://…/image.iso"><input id="vm-hash" placeholder="SHA-256">
<button id="vm-import">Download &amp; verify</button></div>
<p>Choose a local ISO, USB drive or mounted network share</p>
<input type="file" id="vm-file" accept=".iso"><button id="vm-upload">Upload ISO</button>
<progress hidden></progress>
<details id="nas-media"><summary>Import ISO from SMB or NFS</summary>
<p>Choose an ISO in the share root. DroidVE copies it to the media library. The source stays read-only.</p>
<form id="nas-form" autocomplete="off">
<label>Protocol<select name="Protocol"><option>SMB</option><option>NFS</option></select></label>
<label>Server IPv4<input name="Host" placeholder="192.168.1.50" required></label>
<label>Port (optional)<input name="Port" type="number" min="1" max="65535" placeholder="Default"></label>
<label>Share or export<input name="Share" placeholder="ISOs" required></label>
<label>Domain<input name="Domain"></label>
<label>User<input name="User" required></label>
<label>Password<input type="password" name="Password" autocomplete="new-password" required></label>
<label>UID<input name="UID" type="number" min="1" value="1000"></label>
<label>GID<input name="GID" type="number" min="1" value="1000"></label>
<button id="nas-list">List ISOs</button>
<div hidden id="nas-selection">
<label>Network ISO<select name="File"></select></label>
<label>SHA-256 (optional)<input name="SHA256" placeholder="Expected digest"></label>
<button id="nas-copy">Import ISO</button></div>
</form></details>
<details id="vm-disks" open><summary>Disk status</summary><div id="vm-targets"></div></details>
<details id="vm-network"><summary>Connect SMB, NFS or iSCSI storage</summary>
<p>Use a dedicated .dve file on a trusted LAN. Run scripts/storage_peer.py prepare first. For iSCSI, export that image as an exclusive LUN with 512-byte sectors. Reconnect for each boot. Credentials are not saved.</p>
<form id="vm-share-form" autocomplete="off">
<label>Protocol<select name="Protocol"><option>SMB</option><option>NFS</option><option>iSCSI</option></select></label>
<label>Server IPv4<input name="Host" placeholder="192.168.1.50" required></label>
<label>Port (optional)<input type="number" name="Port" min="1" max="65535" placeholder="Default"></label>
<label><span id="vm-share-title">Share or export</span><input name="Share" placeholder="VMs" required></label>
<label>Image name<input name="File" placeholder="SMB-….dve" required></label>
<label>Domain<input name="Domain"></label>
<label>User<input name="User"></label>
<label>Password<input type="password" name="Password" autocomplete="new-password"></label>
<label>Initiator IQN<input name="Initiator" placeholder="iqn.2026-12.example:astra"></label>
<label>LUN<input type="number" name="LUN" min="0" max="65535" value="0"></label>
<label>UID<input name="UID" type="number" min="1" value="1000"></label>
<label>GID<input name="GID" type="number" min="1" value="1000"></label>
<button>Connect</button></form></details>
<h3>Create virtual machine</h3>
<form id="vm-form">
<label>Name<input name="Name" required maxlength="64" value="Debian"></label>

<label>Architecture<select name="Arch"><option value="aarch64">ARM64 · UEFI</option><option value="x86_64">x64 · BIOS</option><option value="uefi">x64 · UEFI</option><option value="i386">x86 · BIOS</option></select></label>
<label>Memory (MiB)<input name="RAM" type="number" min="256" max="6144" value="1536" required></label>
<label>Storage<select name="Storage"><option value="">Internal</option></select></label>
<label>Disk (GiB)<input name="Disk" type="number" min="1" max="256" value="16" required></label>
<label>Installation<select name="Mode"><option value="manual">Manual</option><option value="auto">Debian 13.8 ARM64 · Auto</option></select></label>
<label id="vm-pass" style="display:none">Root password<input type="password" autocomplete="new-password" name="Password" minlength="12"></label>
<span id="setup-check" role="status" hidden></span>
<button class="btn-primary">Create VM</button>
</form></div>
<h3 id="vm-list-title">Virtual machines</h3>
<div id="vm-list"></div></section>
<div id="vm-console" hidden><button id="vm-back">Disconnect</button><button id="vm-full">Full screen</button><button id="vm-audio">Enable audio</button><button id="vm-cad">Ctrl + Alt + Del</button><button id="vm-share">Exchange</button>
<span id="vm-keys" hidden><button id="vm-space">Space</button><button id="vm-enter">Enter</button><button id="vm-escape">Esc</button><button id="vm-reset">Reset</button></span>
<div id="vm-exchange" hidden>
<p>Start droidve-exchange.py in the guest. Only files in ~/DroidVE Exchange are shared.</p>
<input type="file" id="vm-share-file"><button id="vm-send">Send</button>
<input id="vm-remote" placeholder="Guest file name"><button id="vm-receive">Receive</button>
<textarea id="vm-text" placeholder="Paste text here or copy from the guest"></textarea>
<button id="vm-paste">Set guest clipboard</button><button id="vm-copy">Read guest clipboard</button>
</div><div id="vm-screen"></div></div>
<output></output>`;
document.querySelector('.main-panel').append(dialog);
const $=s=>dialog.querySelector(s),say=message=>$('output').textContent=message,base='/api/v1/vms/';
const system=$('#vm-system'),runtime=$('#vm-runtime');
const service=$('#service-template');
const kinds={service:'rootfs',session:'Windows 11 apps',vm:'linux'};
for(const button of dialog.querySelectorAll('[data-kind]')){
 button.onclick=()=>{
  system.value=kinds[button.dataset.kind];
  system.onchange();
  $('#guest-engine').open=false;
 };
}
function chooseKind(engine){
 const kind=engine==='PocketLinux'?'service':engine==='QEMU'?'vm':'session';
 for(const button of dialog.querySelectorAll('[data-kind]')){
  button.setAttribute('aria-pressed',String(button.dataset.kind===kind));
 }
 $('#guest-template').hidden=kind!=='service';
 $('#system-choice').hidden=kind==='service';
 $('#guest-step').textContent=kind==='service'?'Choose a template':kind==='session'?'Choose a system':'Choose an installer';
 for(const option of system.options){
  const valid=kind==='vm'?!!profiles[option.value]&&!['rootfs','Windows 11 apps'].includes(option.value):
      option.value==='Windows 11 apps'||!profiles[option.value];
  option.hidden=!valid&&option.value!==system.value;
 }
 $('#guest-engine').hidden=runtime.options.length<2;
}
const form=$('#vm-form'),field=name=>form.elements.namedItem(name);
const shares=$('#vm-share-form');
shares.onchange=()=>{
 const protocol=shares.elements.Protocol.value;
 const iscsi=protocol==='iSCSI';
 $('#vm-share-title').textContent=iscsi?'Target IQN':'Share or export';
 shares.elements.Share.placeholder=iscsi?'iqn.2026-12.example:disk':protocol==='SMB'?'VMs':'/VMs';
 shares.elements.File.placeholder=protocol+'-….dve';
 const visible={SMB:['Domain','User','Password'],NFS:['UID','GID'],iSCSI:['Initiator','LUN','User','Password']}[protocol];
 for(const key of ['Domain','User','Password','UID','GID','LUN','Initiator']){
 const hidden=!visible.includes(key);
 const input=shares.elements[key];
 input.disabled=hidden;input.parentElement.hidden=hidden;
 input.required=!hidden&&key!=='Domain'&&!(iscsi&&['User','Password'].includes(key));
 }
};
shares.onchange();
shares.onsubmit=async e=>{
 e.preventDefault();
 const q=Object.fromEntries(new FormData(shares));
 shares.elements.Password.value='';
 q.Port=+q.Port;
 if(q.Protocol==='iSCSI')q.LUN=+q.LUN;
 if(q.Protocol==='NFS'){q.UID=+q.UID;q.GID=+q.GID}
 const btn=shares.querySelector('button');btn.disabled=true;
 try{
 const label=await request('storage/connect',q);
 await refresh();field('Storage').value=label;field('Storage').onchange();
 $('#vm-network').open=false;say('Connected '+label);
 }catch(e){say(e.message)}finally{btn.disabled=false}
};
const nas=$('#nas-form'),nf=nas.elements;
function resetNAS(){
 nf.Password.value='';
 nf.File.replaceChildren();nf.SHA256.value='';
 $('#nas-selection').hidden=true;
}
function nasProtocol(){
 const nfs=nf.Protocol.value==='NFS';
 nf.Share.placeholder=nfs?'/ISOs':'ISOs';
 for(const key of ['User','Password','Domain','UID','GID']){
  const hidden=['UID','GID'].includes(key)?!nfs:nfs;
  nf[key].disabled=nf[key].parentElement.hidden=hidden;
  nf[key].required=!hidden&&key!=='Domain';
 }
}
nasProtocol();
nas.oninput=e=>{
 const key=e.target.name;
 if(key==='SHA256')return;
 if(key==='File'){nf.SHA256.value='';return}
 if(key==='Protocol')nasProtocol();
 if(['Host','Port','Protocol','Share'].includes(key))resetNAS();
};
$('#nas-media').ontoggle=()=>{if(!$('#nas-media').open)resetNAS()};
nas.onsubmit=async e=>{
 e.preventDefault();
 const copy=e.submitter===$('#nas-copy');
 const q=Object.fromEntries(new FormData(nas));
 if(!copy){delete q.File;delete q.SHA256}
 if(copy&&!q.File)return say('Choose an ISO first.');
 q.Port=+q.Port;
 if(q.Protocol==='NFS'){q.UID=+q.UID;q.GID=+q.GID}
 const generation=workspace;
 const controls=Array.from(nf).filter(x=>!x.disabled);
 controls.forEach(x=>x.disabled=true);
 say(copy?'Copying ISO to the media library…':'Reading the share root…');
 try{
  const res=await fetch(base+'media/share',{method:'POST',headers:{'X-DroidVE':'1','Content-Type':'application/json'},body:JSON.stringify(q)});
  const result=await res.json();
  if(generation!==workspace||!$('#nas-media').open)return;
  if(!res.ok)throw Error(result.error);
  if(!copy){
   nf.File.replaceChildren(...result.map(f=>new Option(f.Name+' · '+mediaSize(f.Bytes),f.Name)));
   $('#nas-selection').hidden=!result.length;
   nf.SHA256.value='';
   if(result.length)$('#nas-selection').scrollIntoView({block:'center'});
   say(result.length?'':'No compatible ISO files in the share root.');
  }else{
   await refresh();field('ISO').value=result;field('ISO').onchange();
   $('#nas-media').open=false;
   say('Imported '+result+' · SHA-256 '+res.headers.get('X-ISO-SHA256'));
  }
 }catch(err){if(generation===workspace){resetNAS();say(err.message)}}
 finally{controls.forEach(x=>x.disabled=false);if(copy)nf.Password.value=''}
};
function mediaSize(n){return n>=1073741824?(n/1073741824).toFixed(2)+' GiB':(n/1048576).toFixed(1)+' MiB'}
let mediaBytes={};
function mediaDetails(){
 const name=field('ISO').value;
 $('#vm-remove-media').disabled=!name;
 $('#iso-details').textContent=name?[imageArch?.[name]||'Architecture unknown',mediaBytes[name]&&mediaSize(mediaBytes[name]),'Read-only'].filter(Boolean).join(' · '):'No ISOs in the library. Import one below.';
}
const exe=$('#win-exe'),exeResult=$('#win-result');
window.dveFilePicker(exe,'Check .exe');
function clearEXE(){
 exe.value='';exe.onchange();exeResult.textContent='';
 $('#win-check').open=false;
}
async function windowsAdvice(file){
 const invalid='Cannot identify a Windows app. Choose a valid .exe file.';
 if(!/\.exe$/i.test(file.name)||file.size<64)return invalid;
 const header=new DataView(await file.slice(0,64).arrayBuffer());
 if(header.getUint16(0,true)!==0x5a4d)return invalid;
 const offset=header.getUint32(60,true);
 if(offset<64||offset>file.size-94)return invalid;
 const pe=new DataView(await file.slice(offset,offset+264).arrayBuffer());
 const word=i=>pe.getUint16(i,true);
 if(pe.getUint32(0,true)!==0x4550||!word(6)||!(word(22)&2)||word(20)<70||
    offset+24+word(20)+40*word(6)>file.size)return invalid;
 if(word(22)&0x2000)return 'This is a DLL. Choose the application that loads it.';
 if(![2,3].includes(word(92)))return 'This subsystem is outside the tested Windows desktop profiles.';
 const cpu=word(4),wide=word(24)===0x20b;
 if(!wide&&word(24)!==0x10b)return invalid;
 const dirs=wide?112:96;
 if(word(20)<dirs||pe.getUint32(24+dirs-4,true)>(word(20)-dirs)/8)return invalid;
 if(word(20)>=dirs+120&&pe.getUint32(24+dirs-4,true)>14&&pe.getUint32(24+dirs+112,true))
  return 'Managed .NET app · Check its runtime and CPU requirements with the publisher.';
 if(cpu===0xaa64&&wide)return 'ARM64 · Recommended. PocketNT runs ARM64 code directly.';
 if((cpu===0x8664&&wide)||(cpu===0x14c&&!wide))
  return (wide?'x64':'x86')+' · PocketNT uses translation. Choose the ARM64 build if available.';
 return 'CPU type outside the tested ARM64, x64 and x86 profiles.';
}
exe.addEventListener('change',async()=>{
 const file=exe.files[0];
 exeResult.textContent=file?'Reading the executable header…':'';
 if(!file)return;
 let message;
 try{message=await windowsAdvice(file)}catch{message='Could not read the file. Choose a local copy.'}
 if(exe.files[0]===file)exeResult.textContent=message;
});
const profiles={
 linux:['aarch64',1536,16,''],rootfs:['aarch64',1536,16,''],
 'Windows XP':['i386',512,8,'XP'],
 'Windows 7':['x86_64',2048,32,'7'],
 'Windows 10':['uefi',3072,48,'10','windows10ISO'],
 'Windows 11 ARM64':['aarch64',4096,64,'11','windows11arm64'],
 'Windows 11 x64':['uefi',4096,64,'11','windows11']
};
profiles['Windows 11 apps']=profiles['Windows 11 ARM64'];
let kvmBlocks={},engineReady=false;
let checkID=0, verifiedISO='';
function resetSetup(){
 checkID++;verifiedISO='';
 field('Mode').value='manual';
 field('Password').value='';
 field('Password').required=false;
 $('#vm-pass').style.display='none';
 $('#setup-check').hidden=true;
}
function needsDebian(){
 return field('Mode').value==='auto'&&!profiles[system.value]?.[3];
}
function setupReady(){
 return !needsDebian()||!!verifiedISO&&verifiedISO===field('ISO').value&&field('Arch').value==='aarch64'&&!field('Storage').value;
}
function blockFor(arch){
 if(!engineReady)return 'Checking KVM availability…';
 return kvmBlocks[arch==='uefi'?'x86_64':arch]??'KVM unavailable';
}
$('#board-test').onclick=async()=>{
 const btn=$('#board-test'),result=$('#board-result');
 btn.disabled=true;
 result.textContent='Testing the ARM64 board on this host…';
 try{
  const report=await request('check/windows11',{});
  result.textContent=report.kvm?'KVM active. Paused board initialized. Windows installation still required.':'KVM not confirmed.';
 }catch(e){result.textContent=e.message}
 finally{btn.disabled=false}
};
function updateKVM(){
 $('#board-check').hidden=$('#vm-system').value!=='Windows 11 ARM64'||field('Arch').value!=='aarch64';
 const block=blockFor(field('Arch').value);
 const kvm=$('#guest-kvm');
 if(engineReady){
  const capable=Object.values(kvmBlocks).includes('');
  kvm.textContent=capable?'KVM available':'No KVM · Media only';
  kvm.classList.toggle('no-kvm',!capable);
 }
 const alternate=Array.from(runtime.options).find(o=>o.value!=='QEMU');
 const switcher=$('#vm-use-native');
 switcher.hidden=!block||!alternate;
 if(alternate){
 switcher.textContent=alternate.value==='PocketNT'?'Use Windows 11 apps':'Use native Linux';
 switcher.onclick=()=>{runtime.value=alternate.value;showRuntime()};
 }
 $('#vm-kvm span').textContent=block?block+'. ISO boot requires KVM.':'Hardware acceleration · KVM only';
 form.querySelector('button').disabled=!!block||!setupReady();
}
field('Arch').addEventListener('change',()=>{
 if(needsDebian())resetSetup();
 updateKVM();
});
let ntSocket=null,ntSaved=false,ntBusy=false;
const ntText=$('#nt-text'),ntOpen=$('#nt-open'),ntSave=$('#nt-save'),ntRestore=$('#nt-restore'),ntStatus=$('#nt-status');
const ntDesk=$('#nt-desk'),ntMenu=$('#nt-menu'),ntWork=$('#nt-work');
const ntApps={note:'Notepad',tasks:'Task Manager',windows:'Windows apps',prefs:'Settings'};
let ntTop=1,ntClock;
const ntExe=$('#nt-exe'),ntAdvice=$('#nt-exe-result');
window.dveFilePicker(ntExe,'Check .exe');
ntExe.addEventListener('change',async()=>{
 const file=ntExe.files[0];
 ntAdvice.textContent=file?'Reading the executable header…':'';
 if(!file)return;
 try{
  const result=await windowsAdvice(file);
  if(ntExe.files[0]===file)ntAdvice.textContent=result;
 }catch{if(ntExe.files[0]===file)ntAdvice.textContent='Cannot read this file.'}
});
function ntWindows(guests,offline=false){
 const local=location.hostname==='127.0.0.1'&&/; wv\)/.test(navigator.userAgent);
 const guest=guests?.find(g=>g.id==='windows');
 const status=offline?'Unavailable':guest?.status||(local&&window.dvePrepared?.includes('Windows apps')?'Ready':'Setup required');
 const running=status==='Running',ready=running||status==='Ready';
 const shared=running&&guest?.console==='shared';
 $('#nt-win-status').textContent=status+(guest?.progress!=null?' · '+guest.progress+'%':'');
 $('#nt-win-open').hidden=!local||offline;
 $('#nt-win-open').textContent=ready?'Open PocketNT':'View setup';
 $('#nt-win-file').hidden=!local||!ready;
 $('#nt-win-connect').hidden=local||!shared;
 $('#nt-win-help').textContent=offline?'Cannot check the Android host. Reconnecting…':
  !ready?'Set up Windows 11 ARM64 in DroidVE on the tablet. A Windows license and separate download are required.':
  local?'ARM64 programs run directly. Intel apps use translation.':
  shared?'The tablet has shared its Windows screen.':
  guest?.console==='connected'?'Another client is connected.':
  'Open Windows apps on the tablet and choose Share to connect here.';
}
$('#nt-win-connect').onclick=async()=>{
 if(document.fullscreenElement)await document.exitFullscreen();
 window.dveScreen('windows','Windows 11');
};
for(let i=0;i<32;i++){
 const path=document.createElementNS('http://www.w3.org/2000/svg','path');
 path.setAttribute('d',i<16?'M-50 840 Q330 790 475 370 C650 -96 1210 26 1040 280 Q820 588 1400 860Z':'M-120 880 Q410 850 755 364 C1040 -36 1640 245 1250 542 Q970 740 1560 930Z');
 path.setAttribute('transform','translate('+(i%16)*12+' '+(i%16)*11+') rotate('+(-(i%16)*1.5)+' 740 555)');
 path.setAttribute('fill',i<16?'url(#nt-wave)':'url(#nt-crest)');
 path.setAttribute('stroke','#cdefff66');
 $('#nt-folds').append(path);
}
new ResizeObserver(()=>{
 if(!ntWork.clientWidth)return;
 for(const win of ntWork.querySelectorAll('.nt-window:not([hidden]):not(.nt-max)')){
  if(win.offsetLeft+win.offsetWidth>ntWork.clientWidth)win.style.left=Math.max(0,ntWork.clientWidth-win.offsetWidth)+'px';
  if(win.offsetTop+win.offsetHeight>ntWork.clientHeight)win.style.top=Math.max(0,ntWork.clientHeight-win.offsetHeight)+'px';
 }
}).observe(ntWork);
function ntMenuState(open){
 ntMenu.hidden=!open;$('#nt-start').setAttribute('aria-expanded',String(open));
 if(open){$('#nt-search').value='';$('#nt-search').oninput();$('#nt-search').focus()}
}
function ntFront(win){
 win.hidden=false;
 win.style.zIndex=++ntTop;
 for(const el of ntWork.querySelectorAll('.nt-window'))el.classList.toggle('nt-active',el===win);
}
function ntLaunch(id){
 ntMenuState(false);
 const win=$('#nt-'+id);
 ntFront(win);
 if(id==='windows')refresh();
 if(id==='note')ntText.focus({preventScroll:true});
}
for(const [id,title] of Object.entries(ntApps)){
 const win=$('#nt-'+id),bar=win.querySelector('.nt-title');
 for(const target of ['nt-shortcuts','nt-pins','nt-taskbar']){
  const b=document.createElement('button');
  b.innerHTML='<i class="ni-'+id+'"></i>'+(target==='nt-taskbar'?'':title);
  b.title=title;b.setAttribute('aria-label',title);
  b.onclick=()=>{
   if(target==='nt-taskbar'&&!win.hidden&&win.classList.contains('nt-active'))win.hidden=true;
   else ntLaunch(id);
  };
  if(target==='nt-taskbar'){
   const observe=()=>b.classList.toggle('nt-visible',!win.hidden);
   new MutationObserver(observe).observe(win,{attributes:true,attributeFilter:['hidden']});
  }
  $('#'+target).insertBefore(b,target==='nt-taskbar'?$('#nt-clock'):null);
 }
 const maximize=()=>win.classList.toggle('nt-max');
 for(const [name,icon,action] of [['Minimize','—',()=>win.hidden=true],['Maximize','□',maximize],['Close','×',()=>{
  if(id==='note'){
   if(ntText.value&&!confirm('Close Notepad and clear the draft? The saved copy stays until the session ends.'))return;
   ntText.value='';ntControls();
  }
  win.hidden=true;
 }]]){
  const button=document.createElement('button');button.textContent=icon;button.title=name;
  button.setAttribute('aria-label',name+' '+title);button.onclick=action;bar.append(button);
 }
 win.onpointerdown=()=>ntFront(win);
 bar.ondblclick=e=>{if(!e.target.closest('button'))maximize()};
 bar.onpointerdown=e=>{
  if(e.target.closest('button')||win.classList.contains('nt-max'))return;
  const x=e.clientX-win.offsetLeft,y=e.clientY-win.offsetTop;
  bar.setPointerCapture(e.pointerId);
  bar.onpointermove=p=>{
   win.style.left=Math.max(0,Math.min(ntWork.clientWidth-win.offsetWidth,p.clientX-x))+'px';
   win.style.top=Math.max(0,Math.min(ntWork.clientHeight-win.offsetHeight,p.clientY-y))+'px';
  };
  bar.onlostpointercapture=()=>bar.onpointermove=null;
 };
}
$('#nt-start').onclick=()=>ntMenuState(ntMenu.hidden);
ntDesk.addEventListener('pointerdown',e=>{if(!e.target.closest('#nt-menu,#nt-start'))ntMenuState(false)});
$('#nt-search').oninput=e=>{
 for(const b of $('#nt-pins').children)b.hidden=!b.title.toLowerCase().includes($('#nt-search').value.trim().toLowerCase());
};
$('#nt-search').onkeydown=e=>{
 if(e.key==='Enter')$('#nt-pins').querySelector('button:not([hidden])')?.click();
 if(e.key==='Escape')ntMenuState(false);
};
$('#nt-expand').onclick=async()=>{
 if(document.fullscreenElement)await document.exitFullscreen();
 else try{await $('#nt-panel').requestFullscreen()}catch{ntStatus.textContent='Full screen unavailable'}
};
$('#nt-panel').onfullscreenchange=()=>$('#nt-expand').textContent=document.fullscreenElement?'Exit full screen':'Full screen';
$('#nt-end').onclick=$('#nt-power').onclick=()=>{if(ntSocket)ntOpen.click()};
$('#nt-select').onclick=()=>ntText.select();
$('#nt-wrap').onclick=e=>{
 ntText.wrap=ntText.wrap==='off'?'soft':'off';
 e.currentTarget.setAttribute('aria-pressed',String(ntText.wrap!=='off'));
};
$('#nt-font').oninput=e=>ntText.style.fontSize=e.target.value+'px';
for(const b of $('#nt-colors').children)b.onclick=()=>$('#nt-wall').style.filter='hue-rotate('+b.dataset.hue+'deg)';
function ntTime(){
 const now=new Date();
 $('#nt-clock').textContent=now.toLocaleTimeString('en-US',{hour:'numeric',minute:'2-digit'})+'\n'+now.toLocaleDateString('en-US');
}
function ntCaret(){
 const lines=ntText.value.slice(0,ntText.selectionStart).split('\n');
 $('#nt-caret').textContent='Ln '+lines.length+', Col '+(lines.at(-1).length+1);
}
ntText.onkeyup=ntText.onclick=ntCaret;
function ntControls(){
 ntCaret();
 const live=ntSocket?.readyState===WebSocket.OPEN;
 const bytes=new TextEncoder().encode(ntText.value).length;
 $('#nt-size').textContent=bytes.toLocaleString('en-US')+' / 65,536 bytes';
 ntSave.disabled=!live||ntBusy||bytes>65536;
 ntRestore.disabled=!live||ntBusy||!ntSaved;
 ntText.readOnly=ntBusy;
 $('#nt-end').disabled=$('#nt-power').disabled=!ntSocket;
 $('#nt-health').textContent=live?'Running':ntSocket?'Starting':'Stopped';
 ntOpen.textContent=ntSocket?'End session':'Start desktop';
}
function ntEnd(clear){
 const ws=ntSocket;
 ntSocket=null;ntSaved=false;ntBusy=false;
 if(ws)ws.close();
 $('#nt-pid').textContent='—';$('#nt-store').textContent='No saved note';
 if(clear){
  ntText.value='';ntMenuState(false);
  ntExe.value='';ntExe.onchange();ntAdvice.textContent='';
  for(const win of ntWork.querySelectorAll('.nt-window'))win.hidden=true;
  dialog.classList.remove('nt-running');
  if(document.fullscreenElement===$('#nt-panel'))document.exitFullscreen();
 }
 ntStatus.textContent=clear?'Stopped':'Disconnected · Draft kept in this tab';
 ntControls();
}
ntOpen.onclick=()=>{
 if(ntSocket){
  if(!ntText.value||confirm('End the session and delete the temporary note?'))ntEnd(true);
  return;
 }
 const ws=new WebSocket('wss://'+location.host+base+'nt/scratch');
 ntSocket=ws;
 ntStatus.textContent='Starting…';
 ntControls();
 ws.onclose=()=>{if(ntSocket===ws)ntEnd(false)};
 ws.onmessage=e=>{
  if(ntSocket!==ws)return;
  const reply=JSON.parse(e.data);
  if(reply.op==='restore')ntText.value=reply.text;
  dialog.classList.add('nt-running');
  $('#nt-pid').textContent=reply.pid;
  if(reply.op==='ready')ntLaunch('note');
  else $('#nt-store').textContent='Saved note · '+reply.bytes+' bytes';
  ntSaved=reply.op!=='ready';
  ntBusy=false;
  ntStatus.textContent='PID '+reply.pid+' · '+({ready:'Running',save:'Saved',restore:'Restored'})[reply.op];
  ntControls();if(!$('#nt-note').hidden)ntText.focus({preventScroll:true});
 };
};
ntText.oninput=ntControls;
function ntSend(op){
 if(ntBusy||ntSocket?.readyState!==WebSocket.OPEN)return;
 ntBusy=true;ntControls();
 ntSocket.send(JSON.stringify({op,text:op==='save'?ntText.value:''}));
}
ntSave.onclick=()=>ntSend('save');
ntRestore.onclick=()=>ntSend('restore');
ntText.onkeydown=e=>{
 if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='s'){
  e.preventDefault();if(!ntSave.disabled)ntSend('save');
 }
};
ntControls();

function showRuntime(){
 resetSetup();
 const os=system.value,engine=runtime.value;
 $('#win-check').hidden=engine!=='PocketNT';
 if(engine!=='PocketNT')clearEXE();
 const profile=profiles[os];
 chooseKind(engine);
 const isVM=engine==='QEMU';
 if(!isVM){$('#nas-media').open=false;resetNAS()}
 $('#vm-install').hidden=!isVM;$('#vm-native').hidden=isVM;
 const note=$('#vm-advice'),launch=$('#vm-launch');
 const manufacturer=$('#vm-manufacturer');
 $('#session-guide').hidden=true;
 $('#session-trust').hidden=true;
 launch.hidden=false;
 $('#vm-win-file').hidden=true;
 $('#vm-apple-settings').hidden=true;
 manufacturer.hidden=!profile?.[4];
 clearInterval(ntClock);
 $('#nt-panel').hidden=engine!=='DroidVE NT';
 if(engine==='DroidVE NT'){
  ntTime();ntClock=setInterval(ntTime,15000);
  $('#vm-native').hidden=true;
  note.textContent='Experimental ARM64 worker · NT file and memory operations · No Windows installation';
  return;
 }
 ntEnd(true);
 const windows=!!profile?.[3];
 for(const item of $('#vm-source').options)if(item.index)item.disabled=windows;
 if(windows&&$('#vm-source').selectedIndex>0){
 $('#vm-source').selectedIndex=0;
 $('#vm-url').value='';$('#vm-hash').value='';
 }
 if(profile?.[4])manufacturer.href='https://www.microsoft.com/en-us/software-download/'+profile[4];
 if(isVM){
 const [arch,ram,disk,win]=profile;
 field('Arch').value=arch;field('RAM').value=ram;field('Disk').value=disk;
 field('Name').value=win?(os==='Windows 11 apps'?'Windows 11 ARM64':os):'Linux';
 field('Mode').value='manual';field('Mode').disabled=win==='XP'||win==='7';
 field('Mode').options[1].textContent=win?'Windows PE · Partition new disk':'Debian 13.8 ARM64 · Auto';field('Mode').onchange();
 field('Storage').onchange?.();
 suggestArch();
 note.textContent=win==='11'?'Experimental · UEFI + TPM 2.0 · Guest drivers required':win==='10'?'UEFI · Windows PE can partition a new internal disk':win?'Manual setup · Supply a compatible ISO':'Boot an installer with its own kernel';
 if(win)note.textContent+=' · At the DVD prompt, press Space. If you miss it, reset the blank VM and press Space.';
 updateKVM();
 return;
 }
 if(engine==='PocketLinux'){
 const names=window.dveServiceTemplates||[];
 if(service.options.length!==names.length+1){
  const prev=service.value;
  service.replaceChildren(new Option('Custom Linux',''),...names.map(a=>new Option(a.title,a.id)));
  service.value=names.some(a=>a.id===prev)?prev:names[0]?.id||'';
 }
 const describe=()=>{
  const selected=names.find(a=>a.id===service.value);
  launch.textContent=service.value==='droidx'?'Configure Arch Linux':'Configure service';
  note.textContent=selected?.description||'Supply a Linux root filesystem and start command. Guests share the Android kernel.';
 };
 service.onchange=describe;describe();
 launch.href='#';
 launch.onclick=e=>{e.preventDefault();dialog.close();window.dveConfigureService(service.value)};
 return;
 }
 const local=location.hostname==='127.0.0.1'&&/; wv\)/.test(navigator.userAgent);
 const title=engine==='PocketNT'?'Windows apps':os;
 const prepared=window.dvePrepared?.includes(title);
 const host=window.dveHostResources;
 $('#vm-win-file').hidden=!local||engine!=='PocketNT'||!prepared;
 $('#vm-apple-settings').hidden=!local||engine!=='iDroid';
 const consoleProfile=window.dveConsoleProfiles?.[os.toLowerCase()];
 note.textContent=engine==='PocketNT'
 ?'Windows apps require a separate Windows ARM64 download and license. Your ISO is not used. ARM64 runs directly. Intel apps use translation.'
 :'Only one Apple system can run at a time. Switching stops the current Apple guest. '+(consoleProfile?.note||'');
 if(host){
  note.textContent+=' Host resources · '+(host.ram_total_mb/1024).toFixed(1)+' GiB RAM · '+(host.disk_free_mb/1024).toFixed(1)+' GiB storage free.';
  if(!prepared && (host.disk_free_mb<1024 || host.ram_total_mb-host.ram_used_mb<512))
   note.textContent+=' Low resources. Free memory or storage before setup.';
 }
 $('#session-trust').hidden=false;
 $('#session-guide').hidden=local;
 launch.hidden=!local;
 launch.textContent=(prepared?'Open ':'Download and set up ')+title;
 $('#session-guide li').textContent='Choose New Guest → Interactive session → '+(engine==='PocketNT'?'Windows 11 apps':os)+' or open the existing guest.';
 launch.onclick=null;
 if(local)launch.href=engine==='PocketNT'?'/launch/pocketnt':'/launch/idroid/'+os;else launch.removeAttribute('href');
}
system.onchange=()=>{
 const os=system.value;
 const options=os==='nt-scratch'?['DroidVE NT']:os==='rootfs'?['PocketLinux','QEMU']:os==='linux'?['QEMU','PocketLinux']:
 os==='Windows 11 apps'?['PocketNT','QEMU']:os.startsWith('Windows 11')?['QEMU','PocketNT']:profiles[os]?['QEMU']:['iDroid'];
 runtime.replaceChildren(...options.map((name,i)=>new Option(name==='QEMU'?'QEMU · KVM only':name==='PocketNT'?'PocketNT · ARM64 apps':name+' · Native',name)));
 showRuntime();
};
runtime.onchange=showRuntime;
window.addEventListener('dve-guests',()=>{
 if(runtime.value==='PocketNT'||runtime.value==='iDroid')showRuntime();
});
var imageArch;
function suggestArch(){
 if(system.value!=='linux')return;
 const label=imageArch?.[field('ISO').value];
 if(label){field('Arch').value=label;return}
 const iso=field('ISO').value.toLowerCase();
 if(/arm64|aarch64/.test(iso))field('Arch').value='aarch64';
 else if(/amd64|x86_64|x64/.test(iso))field('Arch').value='x86_64';
 else if(/i[3-6]86|x86/.test(iso))field('Arch').value='i386';
}
field('ISO').onchange=()=>{resetSetup();suggestArch();mediaDetails();updateKVM()};
let client,timer,activeID,sound;
function mute(){
 if(sound){sound.ws.close();sound.ctx.close();sound=null}
 $('#vm-audio').textContent='Enable audio';
}
$('#vm-audio').onclick=()=>{
 if(sound)return mute();
 const ctx=new AudioContext(),ws=new WebSocket('wss://'+location.host+base+activeID+'/audio');
 ws.binaryType='arraybuffer';sound={ctx,ws};let next=0;
 ws.onopen=()=>$('#vm-audio').textContent='Mute';
 ws.onclose=()=>{if(sound?.ws===ws)mute()};
 ws.onmessage=e=>{
 if(sound?.ws!==ws)return;
 const samples=new Int16Array(e.data),b=ctx.createBuffer(2,samples.length/2,44100);
 for(let c=0;c<2;c++){
 const channel=b.getChannelData(c);
 for(let i=0;i<channel.length;i++)channel[i]=samples[2*i+c]/32768;
 }
 const source=ctx.createBufferSource();source.buffer=b;source.connect(ctx.destination);
 if(next<ctx.currentTime||next>ctx.currentTime+.35)next=ctx.currentTime+.08;
 source.start(next);next+=b.duration;
 };
};
async function request(path='',data){
 const response=await fetch(base+path,{method:data?'POST':'GET',headers:{'X-DroidVE':'1','Content-Type':'application/json'},body:JSON.stringify(data)});
 const value=await response.json();
 if(!response.ok)throw Error(value.error);
 return value;
}
$('#vm-share').onclick=()=>$('#vm-exchange').hidden=!$('#vm-exchange').hidden;
for(const op of ['copy','paste','send','receive']){
 $('#vm-'+op).onclick=async()=>{
 try{
 const file=$('#vm-share-file').files[0];
 const name=op==='send'?file?.name:op==='receive'?$('#vm-remote').value:'clipboard';
 if(!name||!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,149}$/.test(name))throw Error('Choose a file with a simple name.');
 if(op==='receive'&&location.hostname==='127.0.0.1'&&/; wv\)/.test(navigator.userAgent)){
 location.assign('/save-guest/'+activeID+'/'+name);return;
 }
 const body=op==='send'?file:op==='paste'?$('#vm-text').value:null;
 const r=await fetch(base+activeID+'/exchange/'+op+'/'+name,{method:'POST',headers:{'X-DroidVE':'1'},body});
 if(!r.ok)throw Error((await r.json()).error);
 if(op==='copy')$('#vm-text').value=await r.text();
 if(op==='receive'){
 const a=document.createElement('a');a.href=URL.createObjectURL(await r.blob());a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000);
 }
 say('Exchange complete');
 }catch(e){say(e.message)}
 };
}
function leave(){
 $('#vm-keys').hidden=true;
 $('#vm-exchange').hidden=true;$('#vm-share-file').value='';$('#vm-share-file').onchange();$('#vm-text').value='';$('#vm-remote').value='';
 mute();
 client?.disconnect();client=null;$('#vm-screen').replaceChildren();
 $('#vm-console').hidden=true;$('#vm-panel').hidden=false;
}
function serial(id){
 const term=new window.Terminal({cols:80,rows:24,fontSize:14});
 const ws=new WebSocket('wss://'+location.host+base+id+'/serial','binary');
 ws.binaryType='arraybuffer';
 const session={disconnect(){ws.close();term.dispose()},sendCtrlAltDel(){}};
 client=session;$('#vm-console').hidden=false;$('#vm-panel').hidden=true;
 term.open($('#vm-screen'));term.focus();
 ws.onmessage=e=>term.write(new Uint8Array(e.data));
 term.onData(s=>{if(ws.readyState===1)ws.send(new TextEncoder().encode(s))});
 ws.onclose=()=>{if(client===session){leave();say('Serial link closed')}};
}
async function connect(id){
 const {default:RFB}=await import('/novnc/core/rfb.js');
 $('#vm-console').hidden=false;$('#vm-panel').hidden=true;
 const remote=new RFB($('#vm-screen'),'wss://'+location.host+base+id+'/console');
 client=remote;remote.scaleViewport=true;
 remote.addEventListener('connect',()=>{
 if(client!==remote)return;
 $('#vm-keys').hidden=false;
 say('');
 });
 remote.addEventListener('disconnect',()=>{if(client===remote){client=null;leave();say('Disconnected. Check VM status or close the other console.')}});
}
let workspace=0;
function renderDiskTargets(targets){
 const panel=$('#vm-targets');
 const gib=bytes=>(bytes/1073741824).toFixed(1)+' GiB';
 panel.replaceChildren();
 for(const label of Object.keys(targets).sort()){
  const target=targets[label],row=document.createElement('article'),description=document.createElement('span');
  const protocol=/^(SMB|NFS|iSCSI)-[0-9a-f]{32}$/.exec(label)?.[1];
  const size=target.Capacity?(target.Free==null?gib(target.Capacity)+' disk':gib(target.Free)+' free of '+gib(target.Capacity)):'Capacity unavailable';
  description.textContent=(label||'Internal')+' · '+(target.Online?'Online':'Offline')+' · '+size;
  row.append(description);
  if(!target.Online&&protocol){
   const reconnect=document.createElement('button');
   reconnect.type='button';reconnect.textContent='Reconnect';
   reconnect.onclick=()=>{
    shares.reset();shares.elements.Protocol.value=protocol;shares.onchange();
    shares.elements.File.value=label+'.dve';
    $('#vm-network').open=true;shares.elements.Host.focus();
   };
   row.append(reconnect);
  }
  panel.append(row);
 }
}
async function refresh(){
 const generation=workspace;
 try{
 const {machines,media,mediaBytes:sizes={},available,storage=[],exports={},diskTargets={},diskIssues={},architectures,kvmBlocks:blocks,native}=await request().catch(err=>{
  if(generation===workspace)ntWindows([],true);
  throw err;
 });
 if(generation!==workspace)return;
 ntWindows(native);
 engineReady=true;kvmBlocks=available?(blocks||{}):{};
 imageArch=architectures;mediaBytes=sizes;
 renderDiskTargets(diskTargets);
 const targets=$('[name=Storage]');
 targets.onchange=()=>{
 if(targets.value)resetSetup();
 updateKVM();
 const size=exports[targets.value];
 field('Disk').readOnly=!!size;if(size)field('Disk').value=size;
 };
 for(const name of storage.sort())if(![...targets.options].some(o=>o.value===name))targets.add(new Option(name,name));
 for(const item of targets.options)item.disabled=!!item.value&&!storage.includes(item.value);
 const select=$('[name=ISO]'),prev=select.value;
 if(JSON.stringify([...select.options].map(x=>x.value))!==JSON.stringify(media)){
 select.replaceChildren(...media.map(x=>new Option(x,x)));
 if(media.includes(prev))select.value=prev;else {resetSetup();suggestArch()}
 }
 mediaDetails();updateKVM();
 if(!available&&runtime.value==='QEMU')say('QEMU runtime unavailable on this controller.');
 const list=$('#vm-list');list.replaceChildren();
 for(const [id,m] of Object.entries(machines)){
 if(dialog.dataset.focus&&dialog.dataset.focus!==id)continue;
 const row=document.createElement('article');row.id='machine-'+id;
 const title=document.createElement('span');
 title.textContent=m.Name+' · '+m.Arch+' · '+(m.Paused?'Paused':m.Running?'Running':'Stopped')+' · '+(m.ISO||'Disk')+' · '+(m.Storage||'Internal');
 const blocked=blockFor(m.Arch);
 title.textContent+=m.Running?' · KVM':blocked?' · '+blocked:' · KVM';
 const issue=diskIssues[id];
 if(issue)title.textContent+=' · '+issue;
 row.append(title);
 for(const op of m.Running?['Console','Serial',m.Paused?'Resume':'Pause','Shutdown','Force stop']:['Start',...(m.ISO?['Eject']:media.length?['Insert ISO']:[]),'Delete']){
 const btn=document.createElement('button');btn.textContent=op;
 if((op==='Start'&&blocked)||(issue&&['Start','Resume'].includes(op))){btn.disabled=true;btn.title=issue||blocked;}
 btn.onclick=async()=>{
 try{
 say('');
 activeID=id;
 if(op==='Serial')return serial(id);
 if(op==='Console')return await connect(id);
 if(op==='Insert ISO'){
 const ISO=field('ISO').value;
 if(!ISO||!confirm('Boot '+m.Name+' with '+ISO+'?'))return;
 await request(id+'/insert',{ISO});await refresh();return;
 }
 if(op==='Delete'&&!confirm(m.Storage?'Remove this VM? The disk on '+m.Storage+' will be kept.':'Delete this VM and its internal disk?'))return;
 if(op==='Force stop'&&!confirm('Power off immediately? Unsaved changes can be lost.'))return;
 btn.disabled=true;
 try{
 await request(id+'/'+(op==='Force stop'?'stop':op.toLowerCase()),{});
 if(op==='Delete'){dialog.close();return}
 if(op==='Start'&&m.Windows&&m.ISO&&dialog.open&&!client){
 activeID=id;
 await connect(id);
 }else await refresh();
 }finally{btn.disabled=false}
 }catch(e){say(e.message)}
 };
 row.append(btn);
 }
 list.append(row);
 if(m.Error){const err=document.createElement('pre');err.textContent=m.Error;list.append(err)}
 }
 if(!list.children.length)list.textContent='No local VMs yet.';
 }catch(e){say(e.message)}
}
field('Mode').onchange=async()=>{
 const automatic=field('Mode').value==='auto';
 resetSetup();
 if(!automatic){updateKVM();return}
 const iso=field('ISO').value;
 if(!iso||field('Storage').value){
  updateKVM();say(!iso?'Select a boot ISO first.':'Automatic setup requires an internal disk.');return;
 }
 field('Mode').value='auto';
 if(!needsDebian()){updateKVM();return}
 const id=checkID, status=$('#setup-check');
 status.hidden=false;status.textContent='Checking Debian installer SHA-256…';
 updateKVM();
 try{
  const digest=await request('media/check-debian',{ISO:iso});
  if(id!==checkID)return;
  if(digest!==catalog[0][1])throw Error('Debian installer checksum mismatch.');
  verifiedISO=iso;
  field('Arch').value='aarch64';
  if(+field('Disk').value<12)field('Disk').value=16;
  if(+field('RAM').value<1024)field('RAM').value=1024;
  status.textContent='Verified Debian 13.8 ARM64 · New internal disk';
  $('#vm-pass').style.display='grid';field('Password').required=true;
 }catch(error){
  if(id!==checkID)return;
  resetSetup();status.hidden=false;status.textContent=error.message+' · Manual mode selected.';
 }
 updateKVM();
};
$('#vm-form').onsubmit=async e=>{
 e.preventDefault();if(!setupReady())return say("Verify the boot ISO before automatic setup.");
 const m=Object.fromEntries(new FormData(e.target));m.RAM=+m.RAM;m.Disk=+m.Disk;
 if(m.Storage===undefined||m.Storage!==field('Storage').value)return say('Selected disk is offline. Reconnect it or select another storage target.');
 m.Windows=profiles[system.value]?.[3]||'';
 const detected=imageArch?.[m.ISO];
 if(m.Windows==='11')m.UEFI=true;
 if(blockFor(m.Arch))return say(blockFor(m.Arch));
 if(m.Arch==='uefi'){m.Arch='x86_64';m.UEFI=true}
 if(detected&&detected!==m.Arch&&!(detected==='i386'&&m.Arch==='x86_64'))return say('This installer requires '+detected+'. Choose a matching profile or ISO.');
 m.Auto=m.Mode==='auto';delete m.Mode;
 if(!m.Auto||m.Windows)delete m.Password;
 if(m.Auto&&m.Storage)return say('Automatic setup requires an internal disk.');
 if(m.Auto&&m.Windows&&!confirm('Prepare the new disk for Windows Setup? Select the edition and confirm the license in the console.'))return;
 try{await request('create',m);field('Password').value='';dialog.close();window.dveNavigate('')}catch(e){say(e.message)}
};
system.onchange();
const catalog=[
 ['https://cdimage.debian.org/debian-cd/current/arm64/iso-cd/debian-13.8.0-arm64-netinst.iso','f4e05f67b5c74e3ff7b24c2a8f889960f9eb31fe0c1ac8513d27d5656958b6b3','aarch64'],
 ['https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86/alpine-virt-3.25.1-x86.iso','267606022be1de0c214b9414b787292cf1e5101952c621071a3fb735657c20af','i386'],
 ['https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-virt-3.25.1-x86_64.iso','898a1dbca84095f8d154feb34c190d2e7d0c158057bf4013b41b666212d57352','x86_64'],
 ['https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/aarch64/alpine-virt-3.25.1-aarch64.iso','cf1d3e11b10a910f56c09f5c72209f895ad568cc1bf05518958c3d1675bd4ebd','aarch64']
];
$('#vm-source').onchange=e=>{
 const [url='',hash='',arch]=catalog[e.target.selectedIndex-1]||[];
 $('#vm-url').value=url;$('#vm-hash').value=hash;
 if(arch){resetSetup();field('Arch').value=arch;updateKVM()}
};
$('#vm-import').onclick=async e=>{
 const button=e.target;button.disabled=true;say('Downloading and checking SHA-256…');
 try{
 const file=await request('download',{URL:$('#vm-url').value.trim(),SHA256:$('#vm-hash').value.trim()});
 await refresh();$('[name=ISO]').value=file;field('ISO').onchange();say('Verified '+file);
 }catch(e){say(e.message)}finally{button.disabled=false}
};
$('#vm-remove-media').onclick=async()=>{
 const name=field('ISO').value;
 if(!name||!confirm('Remove '+name+' from the tablet media library?'))return;
 try{
 const response=await fetch(base+'media/'+encodeURIComponent(name),{method:'DELETE',headers:{'X-DroidVE':'1'}});
 if(!response.ok)throw Error((await response.json()).error);
 await refresh();say('Removed '+name);
 }catch(e){say(e.message)}
};
window.dveFilePicker($('#vm-file'),'Choose ISO');
window.dveFilePicker($('#vm-share-file'),'Choose file');
$('#vm-upload').onclick=()=>{
 const file=$('#vm-file').files[0];if(!file)return say('Choose an ISO first.');
 const xhr=new XMLHttpRequest(),bar=$('progress');bar.hidden=false;
 const filename=file.name.replace(/[^\w.-]/g,'_').replace(/^[^a-z0-9]/i,'disk-');
 xhr.open('PUT',base+'media/'+encodeURIComponent(filename));
 xhr.setRequestHeader('X-DroidVE','1');
 xhr.upload.onprogress=e=>{bar.value=e.loaded/e.total};
 xhr.onloadend=async()=>{
 bar.hidden=true;
 if(xhr.status!==201)return say(xhr.responseText||'Upload failed');
 await refresh();field('ISO').value=filename;field('ISO').onchange();say('ISO ready · SHA-256 '+xhr.getResponseHeader('X-ISO-SHA256'));
 };
 xhr.send(file);
};
document.getElementById('iso-open').onclick=async e=>{
 window.dispatchEvent(new Event('dve-disconnect'));
 document.getElementById('service-editor')?.classList.add('hidden');
 const generation=++workspace;
 $('#vm-list').replaceChildren();
 resetNAS();shares.elements.Password.value='';field('Password').value='';
 const id=e.currentTarget.dataset.focus;
 dialog.dataset.focus=id||'';
 $('#vm-list').hidden=$('#vm-list-title').hidden=!id;
 $('header b').textContent=id?'Virtual machine':'New Guest';
 system.value=id?'linux':'rootfs';system.onchange();
 $('#guest-engine').open=false;
 delete e.currentTarget.dataset.focus;
 if(client)leave();
 clearInterval(timer);
 if(e.currentTarget.dataset.system){
 system.value=e.currentTarget.dataset.system;system.onchange();delete e.currentTarget.dataset.system;
 }
 document.body.classList.remove('show-inventory');
 if(!dialog.open)dialog.show();
 dialog.scrollTop=0;
 await refresh();
 if(!dialog.open||generation!==workspace)return;
 if(id){
 const selected=$('#machine-'+id);
 selected?.scrollIntoView({block:'center'});
 selected?.querySelector('button')?.focus();
 }
 timer=setInterval(()=>{if(!client&&!dialog.matches(':has(article button:focus)'))refresh()},3000);
};
$('#vm-close').onclick=()=>dialog.close();
dialog.onclose=()=>{if(dialog.open)return;clearInterval(ntClock);ntEnd(true);workspace++;clearInterval(timer);leave();clearEXE();resetSetup();resetNAS();shares.elements.Password.value='';field('Password').value=''};
$('#vm-back').onclick=leave;
$('#vm-full').onclick=()=>$('#vm-screen').requestFullscreen();
$('#vm-cad').onclick=()=>client?.sendCtrlAltDel();

for(const [id,symbol,code] of [['space',32,'Space'],['enter',0xff0d,'Enter'],['escape',0xff1b,'Escape']]){
 $('#vm-'+id).onclick=()=>client?.sendKey?.(symbol,code);
}
$('#vm-reset').onclick=async()=>{
 if(!client?.sendKey||!confirm('Reset this VM immediately? Unsaved changes can be lost.'))return;
 try{await request(activeID+'/reset',{})}catch(e){say(e.message)}
};

// Hashes are explicitly refreshed, never recomputed by the dashboard polling loop.
const store=document.createElement('dialog');
store.id='image-store';
store.innerHTML=`
 <header><strong>Image Store</strong><button class="btn" type="button" data-close>Close</button></header>
 <section>
 <div class="store-tools"><select aria-label="Image type"><option value="">All images</option>
 <option>ISO</option><option>Service</option><option>Firmware</option></select>
 <input type="search" aria-label="Filter images" placeholder="Filter by filename">
 <button class="btn btn-primary" data-verify>Verify all</button></div>
 <p role="status"></p>
 <div class="store-list"></div>
 <details><summary>Signing key &amp; scope</summary><p>DroidVE verifies the filename, image type, size and SHA-256 against a signed catalog. This does not authorize Android firmware to boot an image. Verification reflects the last scan.</p><code></code></details>
 </section>`;
document.body.append(store);
const findStore=s=>store.querySelector(s);
let entries=[];
function drawStore(){
 const kind=findStore('select').value, term=findStore('input').value.toLowerCase();
 const list=findStore('.store-list');
 list.replaceChildren();
 const rows=entries.filter(i=>(!kind||i.kind===kind)&&i.name.toLowerCase().includes(term));
 for(const item of rows){
  const row=document.createElement('details');
  const summary=document.createElement('summary');
  const title=document.createElement('span'), status=document.createElement('b'), info=document.createElement('small');
  title.textContent=item.name;
  info.textContent=item.kind+(item.size?' · '+mediaSize(item.size):'');
  status.textContent=item.status;
  status.className=item.status==='Verified'?'is-good':item.status==='Not present'?'is-absent':'is-bad';
  summary.append(title,info,status);
  const proof=document.createElement('code');
  proof.textContent=item.signature?'SHA-256 · '+item.sha256+'\nEd25519 · '+item.signature:'This file has no catalog signature.';
  row.append(summary,proof);
  if(item.kind==='ISO'&&item.status==='Verified'){
   const use=document.createElement('button');
   use.className='btn';use.textContent='Select ISO';
   use.onclick=async()=>{
    store.close();
    if(!dialog.open){
     const add=document.getElementById('iso-open');
     add.dataset.system='linux';
     add.click();
    }
    await refresh();
    field('ISO').value=item.name;field('ISO').onchange();
    $('#iso-library').scrollIntoView({block:'center'});
   };
   row.append(use);
  }
  list.append(row);
 }
 if(!rows.length&&entries.length)list.textContent='No matching images.';
}
async function scanStore(){
 const button=findStore('[data-verify]'),message=findStore('[role=status]');
 if(button.disabled)return;
 button.disabled=true;entries=[];drawStore();findStore('code').textContent='';
 message.textContent='Checking image signatures and reading files on the host…';
 try{
  const result=await request('store/verify',{});
  entries=result.images;
  const count=s=>entries.filter(i=>i.status===s).length;
  const ok=count('Verified'),absent=count('Not present'),warn=entries.length-ok-absent;
  message.textContent=ok+' verified · '+absent+' not on this host · '+warn+' need review · '+new Date().toLocaleTimeString();
  findStore('section > details code').textContent='Ed25519 · '+result.publicKey;
  drawStore();
 }catch(e){message.textContent='Verification failed. '+e.message}
 finally{button.disabled=false}
}
function openStore(){
 document.getElementById('host-actions')?.removeAttribute('open');
 findStore('input').value='';findStore('select').value='';
 store.showModal();scanStore();
}
findStore('[data-close]').onclick=()=>store.close();
findStore('[data-verify]').onclick=scanStore;
findStore('input').oninput=drawStore;findStore('select').onchange=drawStore;
document.getElementById('open-image-store')?.addEventListener('click',openStore);
$('#browse-images').onclick=openStore;
