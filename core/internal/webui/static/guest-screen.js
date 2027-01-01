(() => {
  // The browser's default filename caption follows the OS language.
  window.dveFilePicker=(input,title)=>{
    const label=document.createElement('label');
    label.className='btn dve-file-picker';
    const caption=document.createElement('span');
    input.before(label);
    label.append(input,caption);
    input.setAttribute('aria-label',title);
    input.onchange=()=>{caption.textContent=input.files[0]?.name||title};
    input.onchange();
  };
  // Shared by New Guest and the native guest summary. These capabilities
  // describe the module. Each connection still requires a tablet grant.
  window.dveConsoleProfiles={
    windows:{input:'Mouse, wheel, keyboard and Ctrl shortcuts',audio:true,files:true,clipboard:true},
    ios:{input:'Touch, pointer, keyboard and Home',audio:true,files:true,clipboard:true,
      note:'For clipboard access, select Share → Set up clipboard on the tablet, install the guest helper, then reopen Share. Some icons may display incorrectly.'},
    ipados:{input:'Touch, pointer, keyboard and Home',audio:true,files:true,clipboard:true,
      note:'Experimental clipboard. In Share → Set up clipboard, install or update the guest helper, then reopen Share. Books and Photos icons may display incorrectly.'},
    watchos:{input:'Touch, Digital Crown, wheel and side button',audio:true,files:false,clipboard:false,
      note:'Experimental. Press the crown to wake the display. The side button can put it to sleep or fail to open Control Center during setup. List View may still show a grid.'},
    tvos:{input:'Directional pad, keyboard and playback controls',audio:true,files:false,clipboard:false,
      note:'Experimental. Use Remote for the keypad or use arrow keys and Enter.'},
    macos:{input:'Mouse, wheel, keyboard and Command shortcuts',audio:true,files:true,clipboard:true,
      note:'Experimental. Allow 65 GB free for installation. Use the ABC input layout for keyboard control.'}
  };
  const panel=document.createElement('section');
  panel.className='guest-screen';
  panel.hidden=true;
  panel.innerHTML=`
    <header><strong></strong><span class="spacer"></span>
      <button class="btn" data-toggle-remote aria-controls="guest-controls" hidden>Remote</button>
      <button class="btn" data-audio hidden>Enable audio</button>
      <button class="btn" data-full>Full screen</button>
      <button class="btn" data-shutdown hidden>Shut down</button>
      <button class="btn" data-close>Disconnect</button>
    </header>
    <div class="guest-stage">
    <div class="guest-picture"><img draggable="false" tabindex="0" alt="Shared guest screen" title="Click the guest to use the keyboard."></div>
    <div data-remote id="guest-controls" role="group" aria-label="Guest controls" hidden></div>
    </div>
    <output role="status"></output>
    <div data-transfer hidden>
      <details data-files hidden><summary>Files</summary>
        <div class="toolbar"><input type="file"><button class="btn" data-send>Send</button>
          <select aria-label="Guest files"></select><button class="btn" data-refresh>Refresh</button>
          <button class="btn" data-save>Save</button></div>
        <small>Use the DroidVE folder in Downloads or local Files storage. New filenames only, up to 16 MiB.</small>
      </details>
      <details data-clip hidden><summary>Clipboard</summary>
        <div class="toolbar"><textarea aria-label="Transfer text" placeholder="Paste or copy guest text here"></textarea>
          <button class="btn" data-paste>Send text</button><button class="btn" data-copy>Read text</button></div>
      </details>
    </div>`;
  document.querySelector('.main-panel').append(panel);
  const el=sel=>panel.querySelector(sel);
  window.dveFilePicker(el('input'),'Choose file');
  const img=el('img'), note=el('output'), clip=el('textarea'), list=el('select');
  let socket,ctx,next=0,base,pressed=false,desktop=false,guest;
  function clipboardBusy(busy){
    clip.readOnly=busy;
    el('[data-paste]').disabled=el('[data-copy]').disabled=busy;
  }
  function stop(){
    clipboardBusy(false);
    el('[data-shutdown]').hidden=true;
    el('[data-shutdown]').disabled=false;
    if(socket){socket.onclose=socket.onmessage=null;socket.close();socket=null}
    if(ctx){ctx.close();ctx=null}
    if(document.fullscreenElement===panel)document.exitFullscreen().catch(()=>{});
    if(img.src)URL.revokeObjectURL(img.src);
    img.removeAttribute('src');clip.value='';list.replaceChildren();el('input').value='';el('input').onchange();
    el('[data-transfer]').hidden=true;
    for(const d of panel.querySelectorAll('details'))d.open=false;
    panel.hidden=true;pressed=false;next=0;
  }
  window.addEventListener('dve-disconnect',stop);
  window.addEventListener('pagehide',stop);
  el('[data-close]').onclick=stop;
  panel.onfullscreenchange=()=>{
    el('[data-full]').textContent=document.fullscreenElement===panel?'Exit full screen':'Full screen';
    img.focus();
  };
  const key=code=>transmit(Uint8Array.of(3,code));
  const toggle=el('[data-toggle-remote]');
  function showRemote(open){
    el('[data-remote]').hidden=!open;
    toggle.setAttribute('aria-expanded',String(open));
  }
  toggle.onclick=()=>{showRemote(el('[data-remote]').hidden);img.focus()};
  function remoteControls(id){
    const row=el('[data-remote]');
    const buttons={
      tvos:[['Back',111],['Home',122],['Left',21],['Up',19],['Down',20],['Right',22],['Select',66],['Play / Pause',62]],
      watchos:[['Crown up',19],['Crown down',20],['Digital Crown',66],['Side button',111]],
      ios:[['Home',122]],ipados:[['Home',122]]
    }[id]||[];
    row.replaceChildren();
    row.dataset.remote=id;
    toggle.hidden=id!=='tvos'&&id!=='watchos';
    showRemote(buttons.length>0);
    for(const [label,code] of buttons){
      const button=document.createElement('button');
      button.className='btn';
      button.dataset.key=code;
      button.title=label;
      button.setAttribute('aria-label',label);
      button.textContent={Left:'←',Right:'→',Up:'↑',Down:'↓'}[label]||label;
      button.onclick=()=>{key(code);img.focus()};
      row.append(button);
    }
  }
  el('[data-full]').onclick=()=>document.fullscreenElement?document.exitFullscreen():panel.requestFullscreen();
  el('[data-audio]').onclick=async()=>{
    if(ctx){await ctx.close();ctx=null;next=0;el('[data-audio]').textContent='Enable audio';return}
    ctx=new AudioContext();await ctx.resume();el('[data-audio]').textContent='Mute';
  };
  function audio(bytes){
    if(!ctx||bytes.length<=7)return;
    const h=new DataView(bytes.buffer);
    const rate=h.getUint32(1),channels=bytes[5],width=bytes[6]/8;
    if(![1,2].includes(channels)||![2,4].includes(width)||rate<8000||rate>192000)return;
    const count=Math.floor((bytes.length-7)/channels/width);
    if(!count)return;
    const buffer=ctx.createBuffer(channels,count,rate);
    for(let i=0;i<channels;i++){
      const data=buffer.getChannelData(i);
      for(let j=0;j<count;j++){
        const at=7+(j*channels+i)*width;
        data[j]=width===4?h.getFloat32(at,true):h.getInt16(at,true)/32768;
      }
    }
    const sound=ctx.createBufferSource();sound.buffer=buffer;sound.connect(ctx.destination);
    if(next<ctx.currentTime||next>ctx.currentTime+.5)next=ctx.currentTime+.1;
    sound.start(next);next+=buffer.duration;
  }
  function transmit(bytes){
    if(socket?.readyState===WebSocket.OPEN)socket.send(bytes);
  }
  function pointer(e,action){
    const r=img.getBoundingClientRect();
    const at=v=>Math.min(65535,Math.max(0,Math.round(v*65535)));
    const data=new DataView(new ArrayBuffer(5));
    data.setUint8(0,action);
    data.setUint16(1,at((e.clientX-r.left)/r.width));
    data.setUint16(3,at((e.clientY-r.top)/r.height));
    transmit(data.buffer);
  }
  img.oncontextmenu=e=>{if(desktop)e.preventDefault()};
  img.onwheel=e=>{
    if(pressed||!img.src||!e.deltaY||e.ctrlKey)return;
    if(guest==='watchos'){e.preventDefault();key(e.deltaY<0?19:20);return}
    if(!desktop)return;
    e.preventDefault();pointer(e,e.deltaY<0?8:9);
  };
  img.onpointerdown=e=>{if(!e.isPrimary||!img.src)return;
    if(e.button===2&&desktop){e.preventDefault();img.focus();pointer(e,7);return}
    if(e.button!==0)return;
    img.focus();pressed=true;img.setPointerCapture(e.pointerId);pointer(e,0)};
  img.onpointermove=e=>{if(pressed&&e.isPrimary)pointer(e,2)};
  img.onpointercancel=img.onpointerup=e=>{if(pressed&&e.isPrimary){pressed=false;pointer(e,1)}};
  img.onkeydown=e=>{
    if(desktop&&(e.ctrlKey||e.metaKey)&&!e.altKey&&!e.shiftKey&&/^[a-z]$/i.test(e.key)){
      e.preventDefault();transmit(Uint8Array.of(6,e.key.toUpperCase().charCodeAt(0)));return;
    }
    if(e.ctrlKey||e.altKey||e.metaKey)return;
    if(e.key==='Home'&&['ios','ipados','tvos'].includes(guest)){e.preventDefault();key(122);return}
    if(guest==='tvos'&&e.key===' '){e.preventDefault();key(62);return}
    const code={Tab:61,ArrowUp:19,ArrowDown:20,ArrowLeft:21,ArrowRight:22,Enter:66,Backspace:67,Escape:111,Delete:112}[e.key];
    if(code)transmit(Uint8Array.of(3,code));
    else if(/^[ -~]$/.test(e.key))transmit(Uint8Array.of(4,e.key.charCodeAt(0)));
    else return;
    e.preventDefault();
  };
  async function files(op,name='list',body){
    if(!/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$/.test(name))throw Error('Use a filename with letters, digits, dot, dash or underscore.');
    const owner=socket;
    const res=await fetch(base+'files/'+op+'/'+name,{method:'POST',headers:{'X-DroidVE':'1'},body});
    if(owner!==socket)throw Error('Session ended.');
    if(!res.ok)throw Error(op==='list'?'Open local storage in the guest, then select Refresh.':
      op==='put'?'Upload failed. Use a new filename and check the guest folder.':'File unavailable. Refresh the list.');
    return res;
  }
  async function reload(){
    const names=await (await files('list')).json();
    list.replaceChildren(...names.map(name=>new Option(name,name)));
    el('[data-save]').disabled=!names.length;
  }
  const action=(key,fn)=>{el('[data-'+key+']').onclick=async()=>{try{await fn()}catch(err){note.textContent=err.message}}};
  action('refresh',reload);
  el('[data-files]').ontoggle=()=>{if(el('[data-files]').open)el('[data-refresh]').click()};
  action('send',async()=>{
    const file=el('input').files[0];
    if(!file||file.size>16777216)throw Error('Select a file up to 16 MiB.');
    const digest=await (await files('put',file.name,file)).text();
    note.textContent='Sent · SHA-256 '+digest;await reload();
  });
  action('save',async()=>{
    const name=list.value;if(!name)return;
    const a=document.createElement('a');
    a.href=URL.createObjectURL(await (await files('get',name)).blob());
    a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000);
  });
  function requestText(bytes){
    if(clip.readOnly||el('[data-clip]').hidden||socket?.readyState!==WebSocket.OPEN)return;
    clipboardBusy(true);
    note.textContent=['ios','ipados'].includes(guest)?'Waiting for '+(guest==='ios'?'iOS':'iPadOS')+'. Check the guest for a paste request.':'Waiting for the guest clipboard…';
    try{transmit(bytes)}catch(error){clipboardBusy(false);throw error}
  }
  action('paste',()=>{
    const bytes=new TextEncoder().encode(clip.value);
    if(!bytes.length||bytes.length>4087)throw Error('Enter up to 4,087 UTF-8 bytes.');
    requestText(Uint8Array.of(5,...bytes));
  });
  action('copy',()=>requestText(Uint8Array.of(5)));
  window.dveScreen=(id,name)=>{
    stop();
    guest=id;remoteControls(id);
    desktop=id==='windows'||id==='macos';
    base='/api/v1/vms/native/'+encodeURIComponent(id)+'/';
    panel.hidden=false;el('strong').textContent=name+' · Console';
    note.textContent='Connecting to the shared guest screen…';
    el('[data-audio]').hidden=false;
    el('[data-audio]').textContent='Enable audio';
    const ws=socket=new WebSocket('wss://'+location.host+base+'screen','binary');
    ws.binaryType='arraybuffer';
    let shutdownRequested=false;
    const power=el('[data-shutdown]');
    power.onclick=()=>{
      if(socket!==ws||power.hidden||shutdownRequested||ws.readyState!==WebSocket.OPEN)return;
      if(!confirm('Shut down '+name+'? This stops all Apple guests, including a paired watch. Unsaved work may be lost.'))return;
      if(socket!==ws||ws.readyState!==WebSocket.OPEN)return;
      ws.send(Uint8Array.of(10));
      shutdownRequested=power.disabled=true;
      note.textContent='Shutdown requested. Check the guest status in Inventory.';
    };
    ws.onclose=()=>{
      if(socket!==ws)return;
      stop();
      window.dispatchEvent(new CustomEvent('dve-console-ended',{detail:shutdownRequested?'Console closed. Check the guest status in Inventory.':'Open this guest on the tablet and select Share to connect.'}));
    };
    ws.onmessage=e=>{
      if(socket!==ws)return;
      const bytes=new Uint8Array(e.data);
      if(bytes.length===1){
        power.hidden=id==='windows'||!(bytes[0]&4);
        el('[data-transfer]').hidden=!(bytes[0]&3);
        el('[data-files]').hidden=!(bytes[0]&1);el('[data-clip]').hidden=!(bytes[0]&2);
        note.textContent='';
      }else if(bytes[0]===1){
        if(img.src)URL.revokeObjectURL(img.src);
        img.src=URL.createObjectURL(new Blob([bytes.subarray(1)],{type:'image/jpeg'}));
      }else if(bytes[0]===2)audio(bytes);
      else if(bytes[0]===3){clipboardBusy(false);clip.value=new TextDecoder().decode(bytes.subarray(1));note.textContent='Guest text transferred.'}
      else if(bytes[0]===4){
        clipboardBusy(false);
        note.textContent='Guest clipboard unavailable. Check the clipboard helper and paste permission in the guest.';
      }
    };
  };
})();
