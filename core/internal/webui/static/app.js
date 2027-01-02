(() => {
  'use strict';

  const state = {
    authenticated: false,
    cluster: null,
    nodes: [],
    appliances: [],
    tasks: [],
    imageDownloads: [],
    selected: { type: 'datacenter', nodeId: null, guestId: null },
    guestTab: 'summary',
    snapshots: [],
    logs: '',
    logsAuto: true,
    consoleWS: null,
    consoleBuffer: '',
    refreshTimer: null,
    logsTimer: null,
  };

  const $ = (id) => document.getElementById(id);

  function esc(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function showToast(msg, isErr = false) {
    const t = $('toast');
    t.textContent = msg;
    t.style.borderColor = isErr ? 'var(--red)' : 'var(--accent)';
    t.classList.remove('hidden');
    clearTimeout(t._timer);
    t._timer = setTimeout(() => t.classList.add('hidden'), 3200);
  }

  async function api(method, path, body, headers = {}) {
    const opts = {
      method,
      credentials: 'same-origin',
      headers: {...headers},
    };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(path, opts);
    if (res.status === 401) {
      showLogin();
      throw new Error('Unauthorized');
    }
    const text = await res.text();
    let data = {};
    if (text) {
      try { data = JSON.parse(text); } catch { data = { raw: text }; }
    }
    if (!res.ok) {
      throw Object.assign(new Error(data.error || `HTTP ${res.status}`),{status:res.status});
    }
    return data;
  }

  function showLogin() {
    hideService(true);draft=null;
    window.dispatchEvent(new Event("dve-disconnect"));
    $('service-editor').classList.add('hidden');
    if($('vm-manager')?.open)$('vm-manager').close();
    state.authenticated = false;
    closeConsoleWS();
    $('login-overlay').classList.remove('hidden');
    setTimeout(() => $('login-pass').focus(), 50);
  }

  function hideLogin() {
    state.authenticated = true;
    $('login-overlay').classList.add('hidden');
  }

  function formatMB(mb) {
    if (!mb || mb <= 0) return '0 MiB';
    if (mb >= 1024) return (mb / 1024).toFixed(1) + ' GiB';
    return mb + ' MiB';
  }

  function formatBytes(b) {
    if (!b || b <= 0) return '0 B';
    const units = ['B', 'KiB', 'MiB', 'GiB'];
    let i = 0, v = b;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return v.toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
  }

  function formatTime(iso) {
    if (!iso) return '-';
    const d = new Date(iso);
    if (isNaN(d)) return iso;
    return d.toLocaleTimeString([], { hour12: false });
  }

  function pct(used, total) {
    if (!total || total <= 0) return 0;
    return Math.min(100, Math.round((used / total) * 100));
  }

  function findNode(nodeId) {
    return state.nodes.find((n) => n.id === nodeId) || null;
  }

  function findGuest(nodeId, guestId) {
    const n = findNode(nodeId);
    if (!n || !n.instances) return null;
    return n.instances.find((g) => g.id === guestId) || null;
  }

  // The host owns the layout. Keep the edit draft local until explicitly saved.
  const layoutPath='/api/v1/dashboard';
  const widgetTitles={resources:'Resources',device:'Device',alerts:'Attention',applications:'Applications',tasks:'Recent tasks',backups:'Backup activity'};
  let layout={revision:0,widgets:[{id:'resources',wide:true},{id:'applications',wide:true}],favorites:[]};
  let draft=null;
  let layoutSaving=false;
  async function saveLayout(pin=null){
    if(layoutSaving||(!pin&&!draft))return;
    const editing=draft;
    const wanted=pin&&!layout.favorites.includes(pin);
    layoutSaving=true;
    const redraw=()=>{
      renderTree();
      if(state.selected.type==='datacenter')renderMain();
    };
    try{
      for(let attempt=0;attempt<2;attempt++){
        const next={...layout};
        if(pin){
          const rest=layout.favorites.filter(id=>id!==pin);
          next.favorites=wanted?[...rest,pin]:rest;
        }else{
          if(editing!==draft)return;
          const changed=JSON.stringify(layout.widgets)!==editing.original;
          if(changed&&!confirm('Another device changed the widgets. Replace its layout with your draft? Cancel keeps your draft open.'))return;
          next.widgets=editing.widgets;
        }
        try{
          const saved=await api('PUT',layoutPath,next);
          if(saved.revision>=layout.revision)layout=saved;
          if(!pin&&draft===editing)draft=null;
          redraw();
          showToast(pin?(wanted?'Favorite added':'Favorite removed'):'Dashboard saved');
          return;
        }catch(error){
          if(error.status!==409||attempt)throw error;
          const fresh=await api('GET',layoutPath);
          if(fresh.revision>=layout.revision)layout=fresh;
        }
      }
    }catch(error){showToast(error.message,true)}
    finally{layoutSaving=false}
  }
  function updateLink(n,g,includeName=false){
    if(!n.online || !g.update_notice)return '';
    const label=esc(g.name)+' · '+esc(g.update_notice);
    return `<button class="btn btn-sm update-link" data-maintain="${esc(g.id)}" data-host="${esc(n.id)}" aria-label="${label}">${includeName?label:esc(g.update_notice)}</button>`;
  }
  function errorLink(node,guest,includeName=false){
    if (!node.online || !guest.last_error || !['STOPPED','FAILED'].includes(guest.status)) return '';
    const label=esc(guest.name)+' · Review error';
    return `<button class="btn btn-sm update-link" data-review-error="${esc(guest.id)}" data-open="${esc(node.id)}" data-id="${esc(guest.id)}" aria-label="${label}">${includeName?label:'Review error'}</button>`;
  }
  function homeWidgets(host,stats,list){
    const tasks=filter=>state.tasks.filter(filter).slice(0,4).map(t=>'<div class="home-event"><span>'+esc(t.action.replaceAll('_',' '))+'</span><small>'+esc(formatTime(t.started_at))+'</small><b>'+esc(t.status)+'</b></div>').join('');
    const content={
      applications:'<div class="host-guests">'+list+'</div>',
      resources:stats,
      device:'<div class="home-device"><b>'+esc(host.name)+'</b><span>'+esc(host.arch)+' · '+esc(host.android_version||host.os)+'</span><span>'+(host.battery_pct>=0?'Battery '+host.battery_pct+'%':'')+(host.temp_c>0?' · '+host.temp_c.toFixed(1)+' °C':'')+'</span></div>',
      alerts:(host.instances||[]).map(g=>errorLink(host,g,true)+updateLink(host,g,true)).join('')+tasks(t=>t.status==='error')||'<span class="home-clear">✓ No recent task failures</span>',
      tasks:tasks(()=>true)||'No tasks yet',
      backups:tasks(t=>/backup|snapshot|restore/i.test(t.action))||'No recent backup tasks'
    };
    const ws=(draft||layout).widgets;
    const cmd=(key,label,off=false)=>'<button class="btn btn-sm" data-edit="'+key+'" '+(off?'disabled':'')+'>'+label+'</button>';
    const tiles=ws.map(({id,wide},i)=>'<section class="home-widget '+(wide?'wide':'')+'" data-widget="'+id+'" '+(draft?'draggable="true"':'')+'>'+
      (draft?'<div class="widget-tools"><b>'+widgetTitles[id]+'</b>'+cmd('up','Move up',!i)+cmd('down','Move down',i===ws.length-1)+cmd('width',wide?'Half width':'Full width')+cmd('remove','Remove')+'</div>':'')+
      (['resources','applications'].includes(id)?content[id]:'<div class="panel"><div class="panel-header">'+widgetTitles[id]+'</div><div class="panel-body">'+content[id]+'</div></div>')+'</section>').join('');
    const add=Object.keys(widgetTitles).filter(id=>!ws.some(w=>w.id===id)).map(id=>cmd('add-'+id,'+ '+widgetTitles[id])).join('');
    return '<div class="home-tools">'+(draft?add+cmd('cancel','Cancel')+cmd('save','Save dashboard'):cmd('edit','Edit dashboard'))+'</div><div class="home-grid">'+(tiles||'<p>Use Edit dashboard to add widgets.</p>')+'</div>';
  }
  function bindWidgets(){
    const main=$('main-content');
    let dragged;
    const move=(i,j)=>{if(layoutSaving)return;if(i>=0&&j>=0&&i!==j)draft.widgets.splice(j,0,draft.widgets.splice(i,1)[0]);renderDatacenterView()};
    main.querySelectorAll('[data-widget]').forEach((el,i)=>{
      if(!draft)return;
      el.ondragstart=e=>{dragged=i;e.dataTransfer.setData('text/plain',el.dataset.widget)};
      el.ondragover=e=>e.preventDefault();
      el.ondrop=e=>{e.preventDefault();if(Number.isInteger(dragged))move(dragged,i)};
    });
    main.querySelectorAll('[data-edit]').forEach(b=>b.onclick=()=>{
      if(layoutSaving)return;
      const op=b.dataset.edit,i=draft?.widgets.findIndex(w=>w.id===b.closest('[data-widget]')?.dataset.widget);
      if(op==='edit')draft={widgets:layout.widgets.map(w=>({...w})),original:JSON.stringify(layout.widgets)};
      if(op==='cancel')draft=null;
      if(op==='save')return saveLayout();
      if(op==='up'||op==='down')return move(i,i+(op==='up'?-1:1));
      if(op==='width')draft.widgets[i].wide=!draft.widgets[i].wide;
      if(op==='remove')draft.widgets.splice(i,1);
      if(op.startsWith('add-'))draft.widgets.push({id:op.slice(4),wide:true});
      renderDatacenterView();
    });
  }

  // Keep the embedded application outside the polling renderer. Only the
  // management panel is refreshed. Never embed a service at controller origin.
  const workspaces=new Map();
  let activeService=null;
  function hideService(clear=false){
    activeService=null;
    document.body.classList.remove('service-active','service-manage');
    $('service-space').hidden=true;
    for(const frame of workspaces.values()){
      frame.hidden=true;
      if(clear)frame.remove();
    }
    if(clear)workspaces.clear();
  }
  window.dveTrimWorkspaces=()=>{
    let released=0;
    for(const [key,frame] of workspaces){
      if(key===activeService||frame.dataset.keep==='yes')continue;
      frame.remove();
      workspaces.delete(key);
      released++;
    }
    if(released)showToast('Low memory. Inactive app views closed. Services are still running.');
    return released;
  };
  function pruneServices(){
    for(const [key,frame] of workspaces){
      const guest=findGuest(frame.dataset.node,frame.dataset.id);
      if(guest?.status==='RUNNING'&&Object.values(guest.service_urls||{}).includes(frame.src)&&findNode(frame.dataset.node)?.online)continue;
      if(key===activeService)hideService();
      frame.remove();workspaces.delete(key);
    }
  }
  function launchService(nodeId,id){
    const n=findNode(nodeId),g=findGuest(nodeId,id);
    if(!n?.online||g?.status!=='RUNNING')return false;
    const port=(g.ports||[]).find(p=>/^http$/.test(p.name||'http'));
    if(!port)return false;
    const service=resolveServiceURL(n,g,port);
    if(!service.dedicated)return false;
    const url=new URL(service.url);
    if(url.hostname!==location.hostname||url.protocol!==location.protocol||url.origin===location.origin)return false;
    state.guestTab='summary';
    selectView('guest',nodeId,id);
    const key=JSON.stringify([nodeId,id,url.href]);
    const space=$('service-space');
    let frame=workspaces.get(key);
    if(!frame){
      frame=document.createElement('iframe');
      frame.title=g.name;frame.dataset.node=nodeId;frame.dataset.id=id;
      frame.setAttribute('sandbox','allow-scripts allow-same-origin allow-forms allow-downloads');
      frame.referrerPolicy='no-referrer';
      frame.src=url.href;
      space.append(frame);
    }
    workspaces.delete(key);workspaces.set(key,frame);
    const limit=navigator.deviceMemory<=4?2:4;
    while(workspaces.size>limit){
      const oldest=[...workspaces.keys()].find(k=>k!==key&&workspaces.get(k).dataset.keep!=='yes');
      if(!oldest)break;
      workspaces.get(oldest).remove();workspaces.delete(oldest);
    }
    activeService=key;
    const keep=$('service-keep');
    const syncKeep=()=>{
      const pinned=frame.dataset.keep==='yes';
      keep.setAttribute('aria-pressed',String(pinned));
      keep.textContent=pinned?'Kept open ✓':'Keep open';
    };
    syncKeep();
    keep.onclick=()=>{
      if(frame.dataset.keep==='yes')delete frame.dataset.keep;
      else {
        const previous=[...workspaces.values()].find(f=>f.dataset.keep==='yes');
        if(previous && !window.confirm('Stop keeping '+previous.title+' open? Save any unfinished work there first.'))return;
        if(previous)delete previous.dataset.keep;
        frame.dataset.keep='yes';
        showToast('View kept open during app switches. Save changes before reload or sign-out.');
      }
      syncKeep();
    };
    $('service-title').textContent=g.name;
    $('service-manage').textContent='Manage';
    $('service-manage').setAttribute('aria-expanded','false');
    document.body.classList.add('service-active');
    space.hidden=false;frame.hidden=false;
    return true;
  }

  async function refreshAll(render = true) {
    if (!state.authenticated) return;
    try {
      const [clusterRes, appsRes, tasksRes, vmRes, savedLayout, downloadRes] = await Promise.all([
        api('GET', '/api/v1/cluster/resources'),
        api('GET', '/api/v1/appliances'),
        api('GET', '/api/v1/tasks?limit=50'),
        api('GET', '/api/v1/vms/').catch(()=>({machines:{}})),
        api('GET',layoutPath),
        api('GET', '/api/v1/image-downloads').catch(()=>({downloads:[]})),
      ]);
      state.imageDownloads = downloadRes.downloads || [];
      if(savedLayout.revision>=layout.revision)layout=savedLayout;
      state.cluster = clusterRes;
      state.nodes = clusterRes.nodes || [];
      refreshInstallations();
      document.querySelectorAll('dialog[open][data-patch-instance]').forEach(dialog=>{
        const progress=findGuest(dialog.dataset.patchNode,dialog.dataset.patchInstance)?.patch;
        if(progress)showPatchProgress(dialog,progress);
      });
      state.localNode = vmRes.localNode;
      window.dveHostResources = state.nodes.find(n=>n.id===state.localNode && n.online);
      state.localGuests = [
        ...(vmRes.native||[]).map(g=>({...g,native:true,appliance:'ARM64',running:g.status==='Running'})),
        ...Object.entries(vmRes.machines||{}).map(([id,m])=>({id,name:m.Name,appliance:m.Arch,
          kvmReady:vmRes.available && vmRes.kvmBlocks?.[m.Arch]==='',
          target:m.RAM,running:m.Running&&!m.Paused,error:m.Error,
          status:m.Error?'Error':m.Paused?'Paused':m.Running?'Running':'Stopped'}))
      ];
      state.appliances = appsRes.appliances || [];
      window.dveServiceTemplates=state.appliances.filter(a=>a.runtime.adapter==='linux-pocketlinux').map(a=>({
        id:a.metadata.name,title:a.metadata.displayName||a.metadata.name,description:a.metadata.description
      }));
      state.tasks = tasksRes.tasks || [];
      pruneServices();

      updateTopBar();
      renderTree();
      renderTasks();

      if(state.selected.type==='store' && $('main-content').querySelector('.store-grid'))refreshStoreHosts();
      if (render && !draft && !(state.selected.type==='store' && $('main-content').querySelector('.store-grid'))) {
        // Avoid nuking active terminal DOM on background polling!
        if (state.selected.type === 'guest' && ((state.guestTab === 'console' && $('console-screen')) || (state.guestTab==='desktop' && $('uml-screen')))) {
          updateGuestHeaderOnly();
        } else {
          // Keep the current columns visible when polling a narrow viewport.
          const tables = () => [...$('main-content').querySelectorAll('.table-wrap, .panel-body, .tabs')];
          const offsets = tables().map(el => el.scrollLeft);
          renderMain();
          tables().forEach((el,i) => { el.scrollLeft = offsets[i] || 0; });
        }
      }
    } catch (err) {
      if (err.message !== 'Unauthorized') {
        console.error('Refresh error:', err);
      }
    }
  }

  function solo(){
    return state.nodes.length===1 && state.nodes[0].approved && (!state.localNode || state.nodes[0].id===state.localNode);
  }
  window.dveAddress=address=>{
    if (state.lanAddress !== address) {
      if (state.lanAddress !== undefined) {
        showToast(address ? 'LAN address changed. Copy service links again.' : 'LAN unavailable', !address);
      }
      state.lanAddress = address;
      if (state.selected.type === 'guest' && state.guestTab === 'summary') renderGuestView();
    }
    const a=$('host-address');
    a.textContent=address||'LAN unavailable';
    a.href='/host/copy';
    $('node-settings').hidden=false;
    $('avf-settings').hidden=false;
  };
  function updateTopBar() {
    if (!state.cluster) return;
    const sum = state.cluster.summary || {};
    $('cluster-version').textContent = state.cluster.version || 'MVP';
    const pill = $('cluster-status-pill');
    const online = sum.nodes_online || 0;
    const total = sum.nodes_total || 0;
    const running = (sum.guests_running || 0) + (state.localGuests||[]).filter(g=>g.running).length;
    pill.textContent = `${online}/${total} Nodes Online · ${running} Running Guests`;
    if(solo())pill.textContent=state.nodes[0].name+' · '+(online?'Online':'Offline');
    pill.classList.toggle('warn', total === 0 || online < total);
    document.body.classList.toggle('single-host',solo());
  }

  const paths = {
    dc:'M3 21V3h12v18M15 8h6v13M1 21h22M7 7h1m3 0h.1M7 11h1m3 0h.1M7 15h1m3 0h.1',
    node:'M3 4h18v7H3zM3 13h18v7H3zM6 7.5h1m-1 9h1',
    guest:'M2 4h20v13H2zM12 17v4m-5 0h10',
    search:'M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0Zm-2 6 6 6',
    chart:'M3 3v18h18M8 16v-5m5 5V5m5 11V8',
    memory:'M2 6h20v12H2zM6 10v4m4-4v4m4-4v4m4-4v4M6 18v2m4-2v2m4-2v2m4-2v2',
    disk:'M3 6a9 3 0 1 0 18 0 9 3 0 1 0-18 0M3 6v12a9 3 0 0 0 18 0V6M3 12a9 3 0 0 0 18 0',
    box:'M12 2 2 7v10l10 5 10-5V7L12 2Zm0 20V12L2 7m10 5 10-5M7 4.5l10 5',
    refresh:'M20 5v6h-6M4 19v-6h6M20 11a8 8 0 0 0-15-3m-1 5a8 8 0 0 0 15 3',
    theme:'M21 13A9 9 0 1 1 11 3a8 8 0 0 0 10 10Z',
    exit:'M10 4H3v16h7m-1-8h12m-5-5 5 5-5 5',
    terminal:'M4 5l7 7-7 7m9 0h7',
    tasks:'M9 5h12M9 12h12M9 19h12M2 5l1 1 2-2m-3 8 1 1 2-2m-3 8 1 1 2-2',
    menu:'M3 5h18M3 12h18M3 19h18',
    arrow:'M9 5l7 7-7 7',
    plus:'M12 4v16M4 12h16'
  };
  function icon(name) {
    return `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name]}"/></svg>`;
  }

  const folded = new Set();
  let dcTab = 'Summary';
  function renderTree() {
    const q = $('filter-tree').value.toLowerCase().trim();
    const matches = item => [item.name,item.id,item.lan_ip,item.appliance].some(v => v?.toLowerCase().includes(q));
    const row = (type, n, g, expandable, dot) => {
      const item = g || n;
      const key = item?.id || 'root';
      const active = state.selected.type === type && (!n || state.selected.nodeId === n.id) && (!g || state.selected.guestId === g.id);
      const open = !!q || !folded.has(key);
      const name = item?.name || 'Datacenter';
      return `<div class="tree-row tree-${type} ${active?'active':''}">
        ${expandable && !q ? `<button class="branch" data-fold="${esc(key)}" aria-expanded="${open}" aria-label="Toggle ${esc(name)}">${icon('arrow')}</button>` : '<span class="branch"></span>'}
        <button class="tree-item" data-select="${type}" data-node="${esc(n?.id||'')}" data-guest="${esc(g?.id||'')}" title="${esc(name)}">
          <span class="symbol">${icon(item ? type : 'dc')}${dot ? `<i class="dot dot-${dot}"></i>` : ''}</span>
          <span class="tree-label">${esc(name)}</span>
        </button></div>`;
    };
    const locals=state.localGuests||[];
    if(solo()){
      const node=state.nodes[0];
      const guestRow=(g,local,fav=false)=>{
        const key=node.id+":"+(local?"local:":"")+g.id,pinned=layout.favorites.includes(key);
        const status=local?g.status:node.online?(g.status==='RUNNING'?'Running':g.status==='STOPPED'?'Stopped':g.status):'Offline';
        const dot=status==='Running'?'green':['Installing','Downloading','Verifying','CREATING'].includes(status)?'blue':g.error||status==='FAILED'?'red':'gray';
        const attr=local?`data-local-vm="${esc(g.id)}"`:`data-select="guest" data-node="${esc(node.id)}" data-guest="${esc(g.id)}"`;
        return `<div class="tree-row flat-guest ${state.selected.guestId===g.id?'active':''}"><button class="tree-item" ${attr}>
          <span class="symbol">${icon('guest')}<i class="dot dot-${dot}"></i></span>
          <span class="tree-label">${esc(g.name)}</span></button>${fav?'':`<button class="favorite" aria-label="Favorite ${esc(g.name)}" aria-pressed="${pinned}" data-pin="${esc(key)}">${pinned?'★':'☆'}</button>`}</div>`;
      };
      const entries=[...(node.instances||[]).map(g=>[g,false]),...locals.map(g=>[g,true])].filter(([g])=>!q||matches(g));
      const section=(name,items,fav=false)=>items.length? `<details data-group="${name}" ${q||!folded.has(name)?'open':''}><summary class="rail-section">${name} · ${items.length}</summary>${items.map(([g,local])=>guestRow(g,local,fav)).join('')}</details>`:'';
      const pinned=entries.filter(([g,l])=>layout.favorites.includes(node.id+":"+(l?"local:":"")+g.id));
      $('resource-tree').innerHTML=`<div class="tree-row flat-guest ${state.selected.type==='datacenter'?'active':''}"><button class="tree-item" data-select="datacenter">${icon('chart')}Overview</button></div>
        <div class="tree-row flat-guest ${state.selected.type==='node'?'active':''}"><button class="tree-item" data-select="node" data-node="${esc(node.id)}">${icon('node')}${esc(node.name)}</button></div>
        <div class="tree-row flat-guest ${state.selected.type==='store'?'active':''}"><button class="tree-item" data-select="store">${icon('box')}App Store</button></div>
        ${section('Favorites',pinned,true)}${section('Applications',entries.filter(e=>!e[1]))}${section('Native sessions',entries.filter(([g,l])=>l&&g.native))}${section('Virtual machines',entries.filter(([g,l])=>l&&!g.native))}`;
      $('resource-tree').querySelectorAll('details').forEach(el=>el.ontoggle=()=>{
        if(el.isConnected&&!q)el.open?folded.delete(el.dataset.group):folded.add(el.dataset.group);
      });
      return;
    }
    const attached=state.nodes.some(n=>n.id===state.localNode);
    const localRows=items=>items.map(g=>`<div class="tree-row tree-guest ${state.selected.type==='local'&&state.selected.guestId===g.id?'active':''}"><span class="branch"></span>
      <button class="tree-item" data-local-vm="${esc(g.id)}" title="${esc(g.status)}"><span class="symbol">${icon('guest')}<i class="dot dot-${g.error?'red':g.running?'green':['Installing','Downloading','Verifying'].includes(g.status)?'blue':'gray'}"></i></span>
      <span class="tree-label">${esc(g.name)}</span></button></div>`).join('');
    let html = row('datacenter',null,null,state.nodes.length||locals.length);
    if (q || !folded.has('root')) {
      for (const n of state.nodes) {
        const match=g=>!q || matches(n) || matches(g);
        const guests=(n.instances||[]).filter(match);
        const here=n.id===state.localNode?locals.filter(match):[];
        if(q&&!matches(n)&&!guests.length&&!here.length)continue;
        html+=row('node',n,null,guests.length+here.length,!n.approved?'amber':n.online?'green':'red');
        if(q||!folded.has(n.id)){
          for(const g of guests)html+=row('guest',n,g,false,!n.online?'gray':g.status==='RUNNING'?'green':g.status==='FAILED'?'red':'gray');
          html+=localRows(here);
        }
      }
      if(!attached&&locals.length)html+='<div class="tree-row tree-node"><strong>Controller</strong></div>'+localRows(locals.filter(g=>!q||matches(g)));
    }
    html+=`<div class="tree-row flat-guest ${state.selected.type==='store'?'active':''}"><button class="tree-item" data-select="store">${icon('box')}App Store</button></div>`;
    $('resource-tree').innerHTML = html;
  }


  window.dveInventory=()=>state.nodes.flatMap(n=>[
    {type:'node',node:n.id,name:n.name,solo:solo()},
    ...(n.instances||[]).map(g=>({type:'guest',node:n.id,id:g.id,name:g.name,status:g.status})),
    ...(state.localNode===n.id?state.localGuests:[]).map(g=>({type:'local',node:n.id,id:g.id,name:g.name,status:g.status}))
  ]);
  window.dveNavigate=async selection=>{
    if(!state.authenticated)return;
    await refreshAll(false);
    const selected=selection?JSON.parse(selection):{};
    const entry=window.dveInventory().find(g=>g.id===selected.id&&g.node===selected.node&&g.type===selected.type);
    if(entry)selectView(entry.type,entry.node,entry.id||null);
    else selectView('datacenter');
  };
  function selectView(type, nodeId = null, guestId = null) {
    hideService();draft=null;
    window.dispatchEvent(new Event("dve-disconnect"));
    $('service-editor').classList.add('hidden');
    if($('vm-manager')?.open)$('vm-manager').close();
    const switchingGuest = state.consoleWS || state.logsTimer || state.selected.type !== type || state.selected.nodeId !== nodeId || state.selected.guestId !== guestId;
    if (switchingGuest) {
      closeConsoleWS();
      clearLogsTimer();
      state.consoleBuffer = '';
    }
    if (type === 'datacenter') dcTab = 'Summary';
    $('main-content').scrollTop = 0;
    document.body.classList.remove('show-inventory');
    if (state.selected.guestId !== guestId) state.snapshots=[];
    state.selected = { type, nodeId, guestId };
    if (type !== 'guest') {
      state.guestTab = 'summary';
    }
    renderTree();
    renderMain();
  }

  function renderTasks() {
    const tbody = $('tasks-tbody');
    const tasks = state.tasks || [];
    $('tasks-count').textContent = String(tasks.length);
    if (tasks.length === 0) {
      $('tasks-summary').textContent = 'No recent tasks';
      tbody.innerHTML = `<tr><td colspan="8" class="muted">No tasks recorded yet.</td></tr>`;
      return;
    }
    const latest = tasks[0];
    const actionName = t => t.action.replaceAll('_',' ').replace('instance','guest').replace(/^./, c => c.toUpperCase());
    $('tasks-summary').textContent = `${actionName(latest)} (${latest.node_name || latest.node_id || 'cluster'}) — ${latest.status}`;

    tbody.innerHTML = tasks.map((t) => {
      const cls = t.status === 'ok' ? 'chip-ok' : (t.status === 'error' ? 'chip-err' : 'chip-warn');
      return `
        <tr>
          <td class="mono">${esc(formatTime(t.started_at))}</td>
          <td>${esc(t.node_name || t.node_id || '-')}</td>
          <td class="mono">${esc(t.instance_id || '-')}</td>
          <td >${esc(actionName(t))}</td>
          <td>${esc(t.user || '-')}</td>
          <td><span class="chip ${cls}">${esc(t.status)}</span></td>
          <td class="mono">${t.duration_ms ? t.duration_ms + ' ms' : '-'}</td>
          <td>${esc(t.message || '')}</td>
        </tr>
      `;
    }).join('');
  }

  function consoleSummary(guest){
    const profile=guest.native&&window.dveConsoleProfiles?.[guest.id];
    if(!profile)return '';
    const grant=enabled=>enabled?'Optional · Allow on tablet':'Unavailable';
    const guidance=guest.console==='connected'?'A browser is connected. Stop sharing on the tablet to end the session.':
      guest.console==='shared'?'Sharing is enabled. Select Connect in your browser.':
      guest.running?'Open the guest on the tablet and select Share. The browser will show Connect when ready.':
      guest.status==='Ready'?'Start this guest on the tablet, then select Share in its console.':
      'Complete setup on the tablet before sharing this guest.';
    const rows=[
      ['Input',profile.input],
      ['Audio',profile.audio?'Enable in browser':'Unverified'],
      ['Files',grant(profile.files)],
      ['Clipboard',grant(profile.clipboard)]
    ];
    return `<div class="panel console-summary"><div class="panel-header">Remote console</div>
      <div class="panel-body">
      <p>${esc(guidance)}</p>
      ${rows.map(([name,value])=>`<div class="kv-row"><span class="kv-k">${esc(name)}</span><span class="kv-v">${esc(value)}</span></div>`).join('')}
      ${profile.note?`<p>${esc(profile.note)}</p>`:''}</div></div>`;
  }

  function directEndpoint(grant) {
    if (state.lanAddress==='') return '';
    try {
      const host=new URL(state.lanAddress || location.origin).hostname;
      if (!host || host===grant.dashboard || host===grant.address ||
          /^(127\.|0\.|localhost\.?$|\[)/i.test(host)) return '';
      return host+':'+grant.port;
    } catch { return ''; }
  }

  async function accessDialog() {
    const dlg=document.createElement('dialog');
    dlg.className='backup-dialog access-dialog';
    let timer, revision=0, shown='', grantKey='', route='';
    const poll=()=>{clearTimeout(timer); if(dlg.open) timer=setTimeout(()=>update('GET'),3000);};
    document.body.appendChild(dlg);
    dlg.addEventListener('close',()=>{clearTimeout(timer);dlg.remove();},{once:true});
    dlg.showModal();
    const update=async(method,body,headers)=>{
      clearTimeout(timer);
      const current=++revision;
      try {
        const a=await api(method,'/api/v1/wireguard',body,headers);
        if(!dlg.open || current!==revision)return;
        const seconds=a.remainingSeconds??Math.max(0,Math.ceil((Date.parse(a.expires)-Date.now())/1000));
        const remaining=seconds<60?seconds+' sec':Math.ceil(seconds/60)+' min';
        const direct=a.active?directEndpoint(a):'';
        const signature=JSON.stringify({...a,remainingSeconds:undefined,direct});
        const count=dlg.querySelector('[data-remaining]');
        if(a.active && shown===signature && count && !dlg.querySelector('output')){
          count.textContent=remaining;
          poll();
          return;
        }
        const sameGrant=a.active && grantKey===a.publicKey;
        const keepOpen=sameGrant && dlg.querySelector('[data-browser-route]')?.open;
        const keepConfig=sameGrant && dlg.querySelector('[data-peer-config]')?.open;
        if(!sameGrant) route=a.relayConnected?'relay':'direct';
        grantKey=a.active?a.publicKey:'';
        shown=signature;
        const status=a.relayConnected?'Self-hosted relay connected':a.relayEndpoint?'Relay reconnecting':'Direct UDP only';
        const routes=a.dashboard+'/32'+(a.subnet?', '+a.subnet:'');
        dlg.innerHTML=`<h2>WireGuard access</h2>${a.active?
          `<p role="status"><strong>${status}</strong></p>
          <p>One peer · <span data-remaining>${remaining}</span> left · expires at ${esc(new Date(a.expires).toLocaleTimeString())}. Restarting the server revokes access.</p>
          <dl class="access-routes">
            <dt>Dashboard inside the tunnel</dt><dd data-tunnel-url>https://${esc(a.dashboard)}:${esc(a.dashboardPort||location.port||'443')}/</dd>
            <dt>Direct UDP</dt><dd data-direct>${direct?esc(direct):'Use the reachable host address and UDP port '+esc(a.port)}</dd>
            ${a.relayEndpoint?`<dt>Relay UDP</dt><dd data-relay>${esc(a.relayEndpoint)}</dd>`:''}
            <dt>Access scope</dt><dd>${a.subnet?'Dashboard and '+esc(a.subnet):'Dashboard only'}</dd>
          </dl>
          <p>Check the server certificate before signing in. Outside the home network, use a reachable UDP endpoint.</p>
          ${a.relayEndpoint?`<label class="form-group">Standard WireGuard endpoint<select data-endpoint>
            <option value="direct">Direct UDP</option><option value="relay">Self-hosted relay</option>
          </select></label><p>Standard WireGuard uses one endpoint. After switching, update the peer on your device.</p>`:''}
          <details data-peer-config><summary>WireGuard client configuration</summary>
          <p>Set the client address to <strong>${esc(a.address)}/32</strong> and keep its private key on the client.</p>
          <p data-host-hint hidden>Replace HOST with the server address before connecting.</p>
          <pre class="wg-config">[Peer]
PublicKey = ${esc(a.publicKey)}
Endpoint = <span data-peer-endpoint></span>
AllowedIPs = ${esc(routes)}
PersistentKeepalive = 25</pre></details>
          <details data-browser-route><summary>Browser with DroidVE Client</summary>
          <p>Use a reachable IPv4 endpoint and the controller CA. Include these client options</p>
          <pre class="wg-config">-pac -host ${esc(a.dashboard)} -dashboard-port ${esc(a.dashboardPort||location.port||'443')}${a.subnet?' -lan '+esc(a.subnet):''}</pre>
          <p>In a dedicated browser profile, use the automatic proxy URL printed by the client. The default is <code>http://127.0.0.1:18843/proxy.pac</code>.</p>
          <p>Open the tunnel dashboard address above. Use numeric IPv4 addresses for allowed LAN services. Other websites use your local connection.</p></details>
          <button class="btn" data-revoke>Revoke access</button>`:
          `<form><p>Connect one peer for up to an hour. Only the dashboard is shared by default. Direct connections require a reachable UDP port.</p>
          <label class="form-group">Access duration<select name="duration"><option value="1">1 minute</option><option value="5">5 minutes</option><option value="15">15 minutes</option><option value="30">30 minutes</option><option value="60" selected>1 hour</option></select></label>
          <label class="form-group">Client public key<input name="peer" required autocomplete="off" placeholder="WireGuard public key"></label>
          <label class="form-group">UDP port<input type="number" value="51820" min="1024" max="65535" required name="port"></label>
          <label class="form-group">Optional LAN network<input name="subnet" placeholder="e.g. 192.168.1.0/24"></label>
          <p>Adding a network lets this peer connect to TCP and UDP services throughout that private network, including other devices.</p>
          <details><summary>Self-hosted relay</summary>
          <label class="form-group">Secure relay URL<input name="relay" placeholder="wss://relay.example.org/wireguard"></label>
          <label class="form-group">Relay UDP endpoint<input name="endpoint" placeholder="relay.example.org:51831"></label>
          <label class="form-group">Relay token<input type="password" name="token" autocomplete="off"></label>
          <label class="form-group">Optional private CA (PEM)<textarea name="ca"></textarea></label>
          <p>One client per relay session. Reconnect if the client address changes.</p></details>
          <button class="btn btn-primary">Enable access</button></form>`}
          <button class="btn" data-close>Close</button>`;
        dlg.querySelector('[data-close]').onclick=()=>dlg.close();
        if(a.active){
          const picker=dlg.querySelector('[data-endpoint]');
          const selectRoute=()=>{
            const relay=route==='relay' && a.relayEndpoint;
            dlg.querySelector('[data-peer-endpoint]').textContent=relay || direct || 'HOST:'+a.port;
            dlg.querySelector('[data-host-hint]').hidden=Boolean(relay || direct);
          };
          if(picker){
            picker.value=route;
            picker.onchange=()=>{route=picker.value;selectRoute();};
          }
          selectRoute();
          if(keepConfig)dlg.querySelector('[data-peer-config]').open=true;
          if(keepOpen)dlg.querySelector('[data-browser-route]').open=true;
          dlg.querySelector('[data-revoke]').onclick=()=>update('DELETE',undefined,{'If-Match':JSON.stringify(a.publicKey)});
          poll();
        }
        else dlg.querySelector('form').onsubmit=e=>{
          e.preventDefault();
          const f=new FormData(e.target);
          update('POST',{durationMinutes:Number(f.get('duration')),peer:f.get('peer').trim(),port:Number(f.get('port')),subnet:f.get('subnet').trim(),relay:f.get('relay').trim(),relayEndpoint:f.get('endpoint').trim(),relayToken:f.get('token'),relayCA:f.get('ca')});
        };
      } catch(e) {
        if(!dlg.open || current!==revision)return;
        if(!dlg.querySelector('button')){
          dlg.innerHTML='<button class="btn" data-close>Close</button>';
          dlg.querySelector('[data-close]').onclick=()=>dlg.close();
        }
        const status=dlg.querySelector('[role=status]');
        if(status){status.textContent='Status unavailable · checking again';poll();}
        let out=dlg.querySelector('output');
        if(!out){out=document.createElement('output');dlg.appendChild(out);}
        out.textContent=e.message;
      }
    };
    await update('GET');
  }

  const astraLimits={};

  // Recorded NP05J results across development builds, separate from live health.
  const linuxCheck='The shell started, a test file survived restart and an encrypted copy booted.';
  const astraChecks={
    'debian-shell':linuxCheck,ubuntu:linuxCheck,
    alpine:linuxCheck+' Three incremental recovery points were also verified.',
    gitea:'Git push, sign-in and database integrity passed. The restored repository had the same commit.',
    'code-server':'A saved file reopened after restart. The restored editor accepted the original password.',
    postgresql:'A committed row survived restart and recovery. Password authentication passed.',
    redis:'An authenticated client read the same value after restart and recovery.',
    mosquitto:'A subscriber received a retained MQTT message after restart and on the restored broker.',
    'node-red':'The HTTP flow returned the same response after encrypted recovery. The exec node and external function modules are disabled.',
    jellyfin:'H.264 direct playback and seeking passed after installation and encrypted restore. Network change monitoring is disabled. Transcoding was not tested.',
    pihole:'Admin login and DNS filtering over UDP and TCP passed after installation and encrypted restore. Wi-Fi DNS passed on port 15359 before and after restart. Port 53 is unavailable.',
    adguardhome:'DNS allowed and blocked test queries over UDP and TCP on port 15354. Android denied port 53.',
    wireguard:'Direct and relay access, LAN TCP and UDP, and revocation passed in one network. Internet roaming remains unverified.',
    nextcloud:'A 64 KiB WebDAV file survived restart with SQLite. The restored copy matched.',
    syncthing:'Three transfers passed in alternating directions with a newly paired Mac after recovery.',
    filebrowser:'A 100 MiB file transferred in both directions. Retry and recovery matched the checksum. External drives were simulated.',
    immich:'After restoring Immich, PostgreSQL and Redis on new ports, camera search found both photos. Both files matched byte for byte after restart.',
    photoprism:'Camera search returned both imported photos after recovery. The restored file matched.',
    audiobookshelf:'Automatic installation passed. The same test file streamed and resumed at 32 seconds after restart and encrypted recovery.',
    vaultwarden:'The web vault saved a test note, hid it when locked and showed the same text after unlock and encrypted recovery. Tested with a local HTTPS proxy.',
    'home-assistant':'The virtual test light changed state before and after encrypted recovery. Android restricted network adapter discovery. Physical devices were not tested.',
    navidrome:'The original and restored server streamed the same 36,023 test bytes.',
    'llama-cpp':'A local test model generated text, served Open WebUI and answered again on a restored port.',
    'open-webui':'The local model answered twice. The original login worked after recovery.',
    'uptime-kuma':'The original and restored monitors detected an outage and recovery.',
    grafana:'The same five data points returned after restart. The restored database matched.',
    droidx:'Arch Linux booted with its own kernel, desktop and Wine editor. No hardware VM isolation or GPU acceleration.'
  };
  const partialChecks=new Set(['pihole','adguardhome','wireguard','filebrowser','home-assistant','droidx']);
  function astraReport(id){
    const failed=Object.hasOwn(astraLimits,id);
    const known=Object.hasOwn(astraChecks,id);
    const result=failed?'Failed':!known?'Untested':partialChecks.has(id)?'Limited':'Passed';
    const note=failed?astraLimits[id]:known?astraChecks[id]:'No device test recorded.';
    return `<details class="astra-report" data-result="${result}" ${failed?'open':''}>
      <summary>Astra test · ${result}</summary><p>${esc(note)}</p></details>`;
  }

  function serviceLimit(node,name){
    if(node && name==='gitea' && !node.capabilities?.includes('GITEA_OWNER_SETUP'))
      return 'Update the worker for Gitea administrator setup and wait for it to reconnect.';
    if(!node || !Object.hasOwn(astraLimits,name))return '';
    const astra=node.android_model ? node.android_model==='NP05J' : node.name==='NP05J' && node.os==='android';
    return astra ? astraLimits[name] : '';
  }

  let pendingInstall=null;

  function refreshInstallations(){
    const active=state.nodes.flatMap(node=>node.online?(node.instances||[])
      .filter(g=>g.status==='CREATING'&&g.installation)
      .map(g=>({node,g})):[]);
    const downloads=(state.imageDownloads||[]).filter(d=>d.stage==='downloading'||d.stage==='verifying'||d.error);
    for(const id of ['store-progress','cg-progress']){
      const box=$(id);
      if(!box)continue;
      const items=id==='store-progress'?active:active.filter(({node,g})=>
        pendingInstall?.nodeId===node.id&&(pendingInstall.name===g.name||
          (pendingInstall.photoStack&&['postgresql','redis'].includes(g.appliance)&&g.name===pendingInstall.name+'-'+g.appliance)));
      const downloadHTML=downloads.map(d=>{
        const label=d.error?d.error:(d.stage==='verifying'?'Verifying '+d.filename:'Downloading '+d.filename);
        const size=Number(d.size)||0, received=Number(d.received)||0;
        return `<div class="install-progress"><strong>${esc(pendingInstall?.name||d.filename)}</strong>
          <span>${esc(label)}${size?` · ${formatBytes(received)} / ${formatBytes(size)}`:''}</span>
          <progress aria-label="${esc(label)}" max="${size||1}" ${d.stage==='verifying'||d.error?'':`value="${received}"`}></progress></div>`;
      }).join('');
      box.hidden=!items.length && !downloadHTML;
      box.innerHTML=downloadHTML+items.map(({node,g})=>{
        const p=g.installation;
        if(p.stage){
          return `<div class="install-progress"><strong>${esc(g.name)} · ${esc(node.name)}</strong>
            <span>${esc(p.stage)}</span><progress aria-label="${esc(g.name+' '+p.stage)}"></progress></div>`;
        }
        if(p.package){
          const label=p.unpacking?'Verifying and unpacking '+p.package:
            'Downloading package '+p.layer+' of '+p.layers+' · '+p.package;
          return `<div class="install-progress"><strong>${esc(g.name)} · ${esc(node.name)}</strong>
            <span>${esc(label)}</span><progress aria-label="${esc(g.name+' '+label)}" max="${Number(p.layers)}" ${p.unpacking?'':'value="'+Math.max(0,Number(p.layer)-1)+'"'}></progress></div>`;
        }
        const label=(p.unpacking?'Unpacking':'Downloading')+' layer '+p.layer+' of '+p.layers;
        return `<div class="install-progress"><strong>${esc(g.name)} · ${esc(node.name)}</strong>
          <span>${esc(label)} · ${formatBytes(Number(p.received))} / ${formatBytes(Number(p.size))}</span>
          <progress aria-label="${esc(g.name+' '+label)}" max="${Number(p.size)}" ${p.unpacking?'':'value="'+Number(p.received)+'"'}></progress></div>`;
      }).join('');
    }
  }

  function refreshStoreHosts(){
    const available=state.nodes.filter(n=>n.online&&n.approved);
    $('main-content').querySelectorAll('[data-install]').forEach(button=>{
      const id=button.dataset.install;
      const host=available.find(n=>!serviceLimit(n,id));
      button.disabled=available.length>0&&!host;
      const warning=button.disabled?serviceLimit(available[0],id):'';
      button.title=warning;
      let reason=button.closest('.store-card').querySelector('.worker-limit');
      if(warning && !reason){
        reason=document.createElement('p');
        reason.className='worker-limit';
        button.parentElement.before(reason);
      }
      if(reason){reason.textContent=warning;reason.hidden=!warning;}
      button.onclick=()=>openServiceEditor(host?.id,id);
    });
  }

  function renderMain() {
    if(state.selected.type==='store'){
      const apps=state.appliances.filter(a=>a.runtime.adapter==='linux-pocketlinux');
      const cards=apps.map(a=>{
        const m=a.metadata,running=state.nodes.flatMap(n=>n.instances||[]).filter(g=>g.appliance===m.name&&g.status==='RUNNING').length;
        return `<article class="store-card" data-app="${esc(m.name)}"><small>${esc(m.category)} · ${esc(a.runtime.arch)}</small>
        <h3>${esc(m.displayName||m.name)}</h3><span class="muted">${esc(m.version)} · ${running?running+' running':'Not running'}</span><p>${esc(m.description||"")}</p>${astraReport(m.name)}
        <div><span class="muted">${astraLimits[m.name]?'Unavailable on Astra':'Experimental'}</span><button class="btn btn-primary" data-install="${esc(m.name)}">Install</button></div></article>`;
      }).join('');
      $('main-content').innerHTML=`<div class="view-header"><div class="view-title">${icon('box')}<h2>App Store</h2></div><span class="muted">${apps.length+1} entries</span></div><p class="muted">REDMAGIC Astra · Android 16 · Results from development builds. Expand a test to see what was checked.</p><input id="filter-apps" type="search" class="store-search" placeholder="Search apps or categories" aria-label="Search apps or categories"><select id="store-result" aria-label="Filter by Astra test"><option value="">All test results</option><option>Passed</option><option>Limited</option><option>Failed</option><option>Untested</option></select><p class="muted" id="store-matches" role="status"></p><div id="store-progress" role="status" hidden></div><div class="store-grid"><article class="store-card"><small>Network · Built in</small><h3>WireGuard</h3><span class="muted">Direct access</span><p>Connect a client to DroidVE and optionally to private LAN services over TCP and UDP.</p>${astraReport("wireguard")}<div><span class="muted">Experimental</span><button class="btn btn-primary" id="wg-access">Manage</button></div></article>${cards}</div>`;
      const entries=Array.from(document.querySelectorAll('.store-card'),card=>({
        card, outcome:card.querySelector('.astra-report').dataset.result,
        terms:[card.dataset.app,card.querySelector('h3').textContent,card.querySelector('small').textContent,
          card.querySelector('p').textContent].join(' ').toLowerCase()
      }));
      const filterStore=()=>{
        const q=$('filter-apps').value.trim().toLowerCase(),result=$('store-result').value;
        let count=0;
        for(const {card,outcome,terms} of entries){
          card.hidden=!terms.includes(q)||(result!==''&&outcome!==result);
          if(!card.hidden)count++;
        }
        $('store-matches').textContent=count?`Showing ${count} of ${entries.length} entries`:
          'No matching apps. Change the search or test filter.';
      };
      $('filter-apps').oninput=$('store-result').onchange=filterStore;
      filterStore();
      $('wg-access').onclick=accessDialog;
      refreshStoreHosts();
      refreshInstallations();
      return;
    }
    if (state.selected.type === 'datacenter') {
      renderDatacenterView();
    } else if (state.selected.type === 'local') {
      const guest=state.localGuests.find(g=>g.id===state.selected.guestId);
      if(!guest)return selectView('datacenter');
      const host=findNode(state.localNode)?.name||'Controller';
      $('main-content').innerHTML=`<div class="view-header"><div class="view-title">${icon('guest')}<h2>${esc(guest.name)}</h2><span class="chip ${guest.running?'chip-ok':''}">${esc(guest.status)}${Number.isInteger(guest.progress)?' '+guest.progress+'%':''}</span></div>
        <div class="toolbar">${localAction(guest)}
        ${guest.native&&guest.running&&guest.id!=='windows'&&onTablet()?`<a class="btn btn-sm" href="/shutdown/idroid/${encodeURIComponent(guest.name)}">Shut down</a>`:''}
        ${guest.native&&guest.id!=='windows'&&onTablet()?'<a class="btn btn-sm" href="/launch/apple-settings">Apple guest settings</a>':''}</div></div>
        <div class="guest-summary-grid"><div class="panel"><div class="panel-header">Summary</div><div class="panel-body">
        ${[['Node',host],['Guest ID',guest.id],['Architecture',guest.appliance],['Runtime',guest.native?'Native ARM64':'KVM'],['Memory target',guest.target?formatMB(guest.target):'Shared with host']].map(([key,v])=>`<div class="kv-row"><span class="kv-k">${key}</span><span class="kv-v">${esc(v)}</span></div>`).join('')}
        ${guest.error?`<div class="alert-warn">${esc(guest.error)}</div>`:''}</div></div>${consoleSummary(guest)}</div>`;
    } else if (state.selected.type === 'node') {
      renderNodeView();
    } else if (state.selected.type === 'guest') {
      renderGuestView();
    }
  }

  function onTablet(){return location.hostname==='127.0.0.1'&&/; wv\)/.test(navigator.userAgent);
  }
  function localAction(g){
    if(onTablet()&&g.native){
      const path=g.id==='windows'?'pocketnt':'idroid/'+encodeURIComponent(g.name);
      return `<a class="btn btn-primary btn-sm" href="/launch/${path}">${g.running?'Console':g.status==='Ready'?'Start':g.status==='Paused'?'Resume Setup':'View Setup'}</a>`;
    }
    if(g.native&&g.running){
      if(g.console==='shared')return `<button class="btn btn-primary btn-sm" data-screen="${esc(g.id)}">Connect</button>`;
      return `<span class="tablet-action">${g.console==='connected'?'Connected':'Share on tablet'}</span>`;
    }
    if(g.native){
      const label=g.status==='Ready'?'Start on tablet':g.status==='Paused'?'Resume on tablet':'In progress';
      return `<span class="tablet-action" title="Open ${esc(g.name)} in DroidVE on the tablet to continue.">${label}</span>`;
    }
    return `<button class="btn btn-sm" data-manage="${esc(g.id)}">${g.running?'Console':'Manage'}</button>`;
  }
  function localName(g){
    return `<button class="resource" data-local-vm="${esc(g.id)}">${icon('guest')}${esc(g.name)}</button>`;
  }
  // --- Datacenter View ---
  function serviceCondition(node,guest) {
    if(!node.online)return {ok:false,label:'Offline'};
    if(guest.status!=='RUNNING')return {ok:false,label:guest.status==='STOPPED'?'Stopped':guest.status};
    const check=guest.service_check;
    if(!check)return {ok:true,label:'Running'};
    const age=Date.now()-Date.parse(check.time);
    const fresh=Number.isFinite(age)&&Math.abs(age)<=45000;
    const time=Number.isFinite(age)?formatTime(check.time):'Time unavailable';
    return {ok:fresh&&check.responding===true,label:'Running',detail:(fresh?'':'Stale · ')+check.summary+' · '+time};
  }

  function renderDatacenterView() {
    const sum = state.cluster?.summary || {};

    const pendingNodes = state.nodes.filter((n) => !n.approved);

    let pendingHTML = '';
    if (pendingNodes.length > 0) {
      pendingHTML = pendingNodes.map((n) => `
        <div class="alert-warn">
          <div>
            <strong>Pending Node Approval:</strong> ${esc(n.name)} (<span class="mono">${esc(n.id)}</span> · ${esc(n.os)}/${esc(n.arch)}) wants to join the cluster.
          </div>
          <div class="toolbar">
            <button class="btn btn-success btn-sm" data-approve-node="${esc(n.id)}">Approve</button>
            <button class="btn btn-danger btn-sm" data-delete-node="${esc(n.id)}">Reject</button>
          </div>
        </div>
      `).join('');
    }

    const appsHTML = state.appliances.map((a) => {
      const ports = (a.ports || []).map((p) => `${p.guest}${p.lan ? '→' + p.lan : ''}`).join(', ') || 'none';
      return `
        <div class="appliance-card">
          <div class="appliance-head">
            <div>
              <div class="appliance-name">${esc(a.metadata.displayName || a.metadata.name)}</div>
              <div class="muted mono" style="font-size:11px">${esc(a.metadata.name)} · v${esc(a.metadata.version)}</div>
            </div>
            <span class="chip">${esc(a.metadata.category || 'Appliance')}</span>
          </div>
          <div class="appliance-desc">${esc(a.metadata.description || '')}</div>
          <div class="appliance-meta">
            <span class="chip">${esc(a.runtime.adapter)}</span>
            <span class="chip">RAM: ${a.resources.memoryTargetMiB} MiB</span>
            <span class="chip">Ports: ${esc(ports)}</span>
          </div>
          <div style="margin-top:6px;display:flex;justify-content:flex-end;">
            <button class="btn btn-primary btn-sm" data-deploy-app="${esc(a.metadata.name)}">Deploy</button>
          </div>
        </div>
      `;
    }).join('');

    const nodes = state.nodes;
    const guests = nodes.flatMap(n => (n.instances || []).map(g => ({n,g})));
    const online = nodes.filter(n => n.online);
    const total = field => online.reduce((s,n) => s + (n[field] || 0),0);
    const disk = total('disk_total_mb');
    const meter = (name,label,used,capacity) => {
      const percent = pct(used,capacity);
      return `<section class="panel"><div class="panel-header">${icon(name)}${label}</div>
        <div class="usage ${name}"><div class="ring" style="--pct:${percent}%"><b>${capacity?percent+'%':'—'}</b></div>
        <dl><dt>Used</dt><dd>${formatMB(used)}</dd><dt>Free</dt><dd>${formatMB(capacity-used)}</dd><dt>Total</dt><dd>${formatMB(capacity)}</dd></dl></div></section>`;
    };
    const status = (ok,text) => `<span class="condition"><i class="dot dot-${ok?'green':/Downloading|Installing|Verifying/.test(text)?'blue':'gray'}"></i>${esc(text)}</span>`;
    const guestCondition=(n,g)=>{
      const result=serviceCondition(n,g);
      return status(result.ok,result.label)+errorLink(n,g)+(result.detail?`<div class="muted" data-service-result>${esc(result.detail)}</div>`:'');
    };
    const link = (n,g) => `<button class="resource" data-open="${esc(n.id)}" data-id="${esc(g?.id||'')}">${icon(g?'guest':'node')}${esc((g||n).name)}</button>`;
    const table = (kind,title,headers,rows,empty) => `<section class="panel listing"><div class="panel-header">${icon(kind)}${title}<span class="count">${rows.length}</span></div>
      <div class="table-wrap"><table class="data-table"><thead><tr>${headers.map(h=>`<th>${h}</th>`).join('')}</tr></thead>
      <tbody>${rows.join('') || `<tr><td colspan="${headers.length}" class="muted">${empty}</td></tr>`}</tbody></table></div></section>`;
    const nodeTable = table('node','Nodes',['Name','Status','Address','System','Memory','Free space','Battery','Temperature'],nodes.map(n => `<tr>
      <td>${link(n)}</td><td>${status(n.online && n.approved,!n.approved?'Pending':n.online?'Online':'Offline')}</td>
      <td>${esc(n.lan_ip || '—')}</td><td>${n.android_version?'Android '+esc(n.android_version):esc(n.os)}</td>
      <td><div class="barline"><progress value="${pct(n.ram_used_mb,n.ram_total_mb)}" max="100"></progress>${pct(n.ram_used_mb,n.ram_total_mb)}%</div></td>
      <td>${formatMB(n.disk_free_mb)}</td><td>${n.battery_pct>=0?n.battery_pct+'%'+(n.charging?' · Charging':''):'—'}</td>
      <td>${n.temp_c>0?n.temp_c.toFixed(1)+' °C':'—'}</td></tr>`),'Add a node to connect your first device.');
    const guestTable = table('guest','Guests',['Name','Status','Node','Guest ID','Memory','Target','Service',''],guests.map(({n,g}) => {
      const running = n.online && g.status==='RUNNING';
      const url = running && g.ports?.length && !g.ports[0].protocol && resolveServiceURL(n,g,g.ports[0]).url;
      return `<tr><td>${link(n,g)}${updateLink(n,g)}</td><td>${guestCondition(n,g)}</td>
        <td>${esc(n.name)}</td><td class="mono">${esc(g.id)}</td><td>${running?formatMB(g.ram_mb):'—'}</td>
        <td>${formatMB(g.memory_target_mib)}</td><td>${url?`<a href="${esc(url)}" target="_blank" rel="noopener">Open ↗</a>`:'—'}</td>
        <td><button class="btn btn-sm" data-console data-open="${esc(n.id)}" data-id="${esc(g.id)}" ${running?'':'disabled'}>${icon('terminal')}Console</button></td></tr>`;
    }).concat(state.localGuests.map(g=>`<tr><td>${localName(g)}</td><td>${status(g.running,g.status)}${Number.isInteger(g.progress)?' '+g.progress+'%':''}</td>
      <td>${esc(findNode(state.localNode)?.name||'Controller')}</td><td class="mono">${esc(g.id)}</td><td>—</td>
      <td>${g.target?formatMB(g.target):'—'}</td><td>${g.native?'Native':'KVM'}</td><td>${localAction(g)}</td></tr>`)),'No guests yet. Select New Guest to deploy an appliance.');
    const summary = `<div class="overview">
      <section class="panel"><div class="panel-header">${icon('chart')}Cluster status</div>
      <div class="health"><div>${icon('node')}Nodes online <b>${online.length} / ${nodes.length}</b></div>
      <div>${icon('guest')}Guests running <b>${(sum.guests_running||0)+state.localGuests.filter(g=>g.running).length} / ${guests.length+state.localGuests.length}</b></div>
      <div>${icon('box')}Appliances <b>${state.appliances.length}</b></div></div></section>
      ${meter('memory','Memory usage',total('ram_used_mb'),total('ram_total_mb'))}
      ${meter('disk','Storage usage',disk-total('disk_free_mb'),disk)}</div>`;
    if(solo()){
      const host=nodes[0];
      const count=guests.length+state.localGuests.length;
      const active=guests.filter(({g})=>host.online&&g.status==='RUNNING').length+state.localGuests.filter(g=>g.running).length;
      const gauge=(label,kind,used,capacity,readout)=>`<div class="host-stat ${kind}"><div>${icon(kind)}${label}<b>${readout}</b></div>
        <progress value="${pct(used,capacity)}" max="100"></progress></div>`;
      const hostStats=`<section class="host-stats">
        ${gauge('Running','guest',active,count,active+' / '+count)}
        ${gauge('Memory','memory',host.ram_used_mb,host.ram_total_mb,formatMB(host.ram_used_mb)+' / '+formatMB(host.ram_total_mb))}
        ${gauge('Storage','disk',host.disk_total_mb-host.disk_free_mb,host.disk_total_mb,formatMB(host.disk_free_mb)+' free')}
      </section>`;
      const rows=guests.map(({n,g})=>{
        const running=n.online&&g.status==='RUNNING';
        const service=running&&g.ports?.length&&!g.ports[0].protocol&&resolveServiceURL(n,g,g.ports[0]).url;
        return `<tr><td>${link(n,g)}${updateLink(n,g)}</td><td>${guestCondition(n,g)}</td>
          <td>${esc(g.appliance||'Linux')}</td><td>${esc(g.appliance==='droidx'?'ARM64 UML':g.adapter==='linux-pocketlinux'?'Linux service':g.adapter)}</td>
          <td>${running?formatMB(g.ram_mb):'—'}</td>
          <td>${service?`<button class="btn btn-sm" data-open="${esc(n.id)}" data-id="${esc(g.id)}">Open</button>`:''}</td>
          <td><button class="btn btn-sm" ${running?'data-console':''} data-open="${esc(n.id)}" data-id="${esc(g.id)}">${running?'Console':'Manage'}</button></td></tr>`;
      });
      for(const g of state.localGuests){
        const label=g.status+(Number.isInteger(g.progress)?' '+g.progress+'%':'');
        rows.push(`<tr><td>${localName(g)}</td><td>${status(g.running,label)}</td>
          <td>${esc(g.appliance)}</td><td>${g.native?'Interactive':(g.running||g.kvmReady)?'KVM VM':'KVM required'}</td><td>—</td><td></td><td>${localAction(g)}</td></tr>`);
      }
      const list=table('guest','Guests',['Name','Status','Profile','Mode','Memory','Service','Actions'],rows,'Select New Guest to begin.');
      $('main-content').innerHTML=`<div class="view-header host-heading"><div class="view-title">${icon('node')}<h2>${esc(host.name)}</h2>
         ${status(host.online,host.online?'Online':'Offline')}<span class="muted">${host.android_version?'Android '+esc(host.android_version):esc(host.os)} · ${esc(host.arch)}</span></div>
         <span class="muted updated">${host.battery_pct>=0?'Battery '+host.battery_pct+'%   ·   ':''}${host.temp_c>0?host.temp_c.toFixed(1)+' °C   ·   ':''}Updated ${esc(formatTime(new Date()))}</span></div>
         ${homeWidgets(host,hostStats,list)}`;
      bindWidgets();
    }else{
    const views = {Summary:summary+nodeTable+guestTable,Nodes:nodeTable,Guests:guestTable,Appliances:`<div class="appliance-grid">${appsHTML}</div>`};
    $('main-content').innerHTML = `<div class="view-header"><div class="view-title">${icon('dc')}<h2>Datacenter</h2>
      <span class="muted">${esc(state.cluster?.cluster_name)}</span></div>
      <span class="muted updated">Updated ${esc(formatTime(new Date()))}</span></div>
      <div class="tabs">${Object.keys(views).map((name,i)=>`<button class="tab ${dcTab===name?'active':''}" data-section="${name}">${icon(['chart','node','guest','box'][i])}${name}</button>`).join('')}</div>
      ${pendingHTML}${views[dcTab]}`;
    document.querySelectorAll('[data-section]').forEach(btn => btn.onclick = () => {
      dcTab = btn.dataset.section;
      renderDatacenterView();
    });
    }
    bindServiceActions();
    document.querySelectorAll('[data-open]').forEach(btn => btn.onclick = () => {
      if(!btn.hasAttribute('data-console')&&btn.dataset.id&&launchService(btn.dataset.open,btn.dataset.id))return;
      state.guestTab = btn.hasAttribute('data-console') ? 'console' : 'summary';
      selectView(btn.dataset.id?'guest':'node',btn.dataset.open,btn.dataset.id || null);
    });


    document.querySelectorAll('[data-deploy-app]').forEach((btn) => {
      btn.addEventListener('click', () => openServiceEditor(null, btn.dataset.deployApp));
    });
    document.querySelectorAll('[data-approve-node]').forEach((btn) => {
      btn.addEventListener('click', () => approveNode(btn.dataset.approveNode));
    });
    document.querySelectorAll('[data-delete-node]').forEach((btn) => {
      btn.addEventListener('click', () => deleteNode(btn.dataset.deleteNode));
    });
    bindCopyButtons();
  }

  function renderPairingBlock(p) {
    const cmd = `droidve agent --controller "${p.controller_url}" --pairing-code ${p.code} --node-name worker-1 --insecure-tls`;
    return `
      <div class="pairing-layout">
        <div class="qr-box">${p.qr_svg}</div>
        <div class="pairing-details">
          <div class="stat-label">6-Digit Pairing Code</div>
          <div class="pairing-code">${esc(p.code)}</div>
          <div class="kv-row"><span class="kv-k">Controller URL</span><span class="kv-v mono">${esc(p.controller_url)}</span></div>
          <div class="kv-row"><span class="kv-k">CA Fingerprint</span><span class="kv-v mono">${esc(p.fingerprint || 'Plain HTTP mode')}</span></div>
          <div class="kv-row"><span class="kv-k">Expires</span><span class="kv-v">${esc(formatTime(p.expires_at))}</span></div>
          <div style="margin-top:10px">
            <div style="display:flex;justify-content:space-between;align-items:center">
              <span class="stat-label">CLI Join Command</span>
              <button class="btn btn-sm btn-secondary" data-copy="${esc(cmd)}">Copy Command</button>
            </div>
            <div class="code-block">${esc(cmd)}</div>
          </div>
          <div style="margin-top:8px">
            <div style="display:flex;justify-content:space-between;align-items:center">
              <span class="stat-label">Android Join URI</span>
              <button class="btn btn-sm btn-secondary" data-copy="${esc(p.join_uri)}">Copy URI</button>
            </div>
            <div class="code-block">${esc(p.join_uri)}</div>
          </div>
        </div>
      </div>
    `;
  }

  function bindCopyButtons() {
    document.querySelectorAll('[data-copy]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        try {
          await navigator.clipboard.writeText(btn.dataset.copy);
          showToast('Copied to clipboard');
        } catch {
          showToast('Copy failed', true);
        }
      });
    });
  }

  function resolveServiceURL(node, guest, p) {
    const fallback = `/proxy/${encodeURIComponent(node.id)}/${encodeURIComponent(guest.id)}/${p.guest}/`;
    const urls = guest.service_urls || {};
    const name = p.name || 'http';
    const duplicate = guest.ports.slice(0,guest.ports.indexOf(p)).some(port => (port.name || 'http') === name);
    const key = duplicate ? `${name}-${p.guest}` : name;
    const dedicated = Object.prototype.hasOwnProperty.call(urls,key) && urls[key];
    return {
      url: dedicated || fallback,
      dedicated: Boolean(dedicated),
      fallback,
    };
  }

  // --- Node View ---
  function renderNodeView() {
    const node = findNode(state.selected.nodeId);
    if (!node) {
      selectView('datacenter');
      return;
    }
    const ramPct = pct(node.ram_used_mb, node.ram_total_mb);
    const statusChip = !node.approved
      ? '<span class="chip chip-warn">Pending Approval</span>'
      : (node.online ? '<span class="chip chip-ok">Online</span>' : '<span class="chip chip-err">Offline</span>');

    const guests = node.instances || [];
    const more=node.id===state.localNode?state.localGuests:[];
    const guestRows = guests.length+more.length === 0
      ? `<tr><td colspan="7" class="muted">No guests on this node yet. Click "+ Create Guest" to deploy one.</td></tr>`
      : guests.map((g) => {
          const stCls = g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : '');
          const ports = (g.ports || []).map((p) => {
            if(p.name==='dns'&&p.lan){
            const status={listening:'Listening on TCP and UDP',disabled:'LAN forwarding disabled on this worker',unavailable:'LAN port unavailable. Check for a port conflict.'};
            const detail=Object.hasOwn(status,g.dns_forwarding)?status[g.dns_forwarding]:'Forwarding requested';
            return '<div class="kv-row">'+label+' · '+esc((p.protocol||'tcp').toUpperCase())+' · '+detail+'</div>';
          }
          if(p.protocol&&p.protocol!=='http')return '<span class="chip">'+esc(p.name)+' · '+esc(p.protocol.toUpperCase())+' '+p.guest+'</span>';
          const svc = resolveServiceURL(node, g, p);
            return g.status === 'RUNNING'
              ? `<a href="${esc(svc.url)}" target="_blank" rel="noopener" class="chip chip-ok" style="text-decoration:none" title="${esc(svc.url)}">${esc(p.name || 'port')}:${p.guest} &#8599;</a>`
              : `<span class="chip">${esc(p.name || 'port')}:${p.guest}</span>`;
          }).join(' ') || '<span class="muted">-</span>';
          return `
            <tr>
              <td><a href="#" data-open-guest="${esc(g.id)}" style="color:var(--text);font-weight:600;text-decoration:none">${esc(g.name)}</a><div class="muted mono" style="font-size:11px">${esc(g.id)}</div>${g.update_notice?`<small>${esc(g.update_notice)}</small>`:""}</td>
              <td><span class="chip ${stCls}">${esc(g.status)}</span></td>
              <td class="mono">${esc(g.adapter)}</td>
              <td class="mono">${g.pid || '-'}</td>
              <td class="mono">${formatMB(g.ram_mb)}</td>
              <td>${ports}</td>
              <td>
                <div class="toolbar">
                  ${g.status !== 'RUNNING'
                    ? `<button class="btn btn-success btn-sm" data-gact="start" data-gid="${esc(g.id)}">Start</button>`
                    : `<button class="btn btn-secondary btn-sm" data-gact="stop" data-gid="${esc(g.id)}">Stop</button>`}
                  <button class="btn btn-secondary btn-sm" data-open-console="${esc(g.id)}">Console</button>
                  <button class="btn btn-danger btn-sm" data-gact="delete" data-gid="${esc(g.id)}">Delete</button>
                </div>
              </td>
            </tr>
          `;
        }).join('');

    const androidCard = (node.android_version || node.battery_pct >= 0 || node.temp_c > 0) ? `
      <div class="stat-card">
        <div class="stat-label">Device Telemetry</div>
        <div class="stat-value">${node.battery_pct >= 0 ? node.battery_pct + '%' : 'AC'}</div>
        <div class="stat-sub">
          ${node.charging ? 'Charging' : 'On Battery'}
          ${node.temp_c > 0 ? ` · ${node.temp_c.toFixed(1)} °C` : ''}
          ${node.android_version ? ` · Android ${esc(node.android_version)}` : ''}
        </div>
      </div>
    ` : '';

    $('main-content').innerHTML = `
      <div class="view-header">
        <div class="view-title">
          ${icon('node')}<h2>Node: ${esc(node.name)}</h2>
          ${statusChip}
          <span class="chip mono">${esc(node.os || '?')}/${esc(node.arch || '?')}</span>
        </div>
        <div class="toolbar">
          ${!node.approved ? `<button class="btn btn-success" id="node-approve">Approve Node</button>` : ''}
          <button class="btn btn-secondary" id="node-import" ${!node.online ? 'disabled' : ''}>Restore backup</button>
          <button class="btn btn-primary" id="node-create-guest" ${!node.online ? 'disabled' : ''}>+ Create Guest</button>
          <button class="btn btn-danger" id="node-remove">Remove Node</button>
        </div>
      </div>

      <div class="card-grid">
        <div class="stat-card">
          <div class="stat-label">Memory Usage</div>
          <div class="stat-value">${ramPct}%</div>
          <div class="progress"><div class="progress-fill ${ramPct > 85 ? 'crit' : ramPct > 70 ? 'high' : ''}" style="width:${ramPct}%"></div></div>
          <div class="stat-sub">${formatMB(node.ram_used_mb)} / ${formatMB(node.ram_total_mb)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Free Storage</div>
          <div class="stat-value">${formatMB(node.disk_free_mb)}</div>
          <div class="stat-sub">Total: ${formatMB(node.disk_total_mb)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Host Details</div>
          <div class="stat-value" style="font-size:17px">${esc(node.hostname || node.name)}</div>
          <div class="stat-sub mono">${esc(node.lan_ip || 'outbound-ws')} · Page ${node.page_size || 4096}B</div>
        </div>
        ${androidCard}
      </div>

      <div class="panel">
        <div class="panel-header"><span>Capabilities &amp; Runtime Adapters</span></div>
        <div class="panel-body">
          <div class="appliance-meta">
            ${(node.adapters || []).map((a) => `<span class="chip chip-ok">adapter:${esc(a)}</span>`).join('')}
            ${(node.capabilities || []).map((c) => `<span class="chip">${esc(c)}</span>`).join('') || '<span class="muted">Awaiting heartbeat...</span>'}
          </div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header">
          <span>Guests on ${esc(node.name)} (${guests.length+more.length})</span>
        </div>
        <div class="panel-body" style="padding:0">
          <table class="data-table">
            <thead>
              <tr>
                <th>Name / ID</th>
                <th>Status</th>
                <th>Adapter</th>
                <th>PID</th>
                <th>RAM</th>
                <th>Ports (Proxy)</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>${guestRows}${more.map(g=>`<tr><td>${localName(g)}</td><td>${esc(g.status)}</td><td>${g.native?'Native':'KVM'} · ${esc(g.appliance)}</td><td>—</td><td>—</td><td>—</td><td>${localAction(g)}</td></tr>`).join('')}</tbody>
          </table>
        </div>
      </div>
    `;

    $('node-import').onclick = () => importBackup(node);
    $('node-create-guest')?.addEventListener('click', () => openServiceEditor(node.id));
    $('node-approve')?.addEventListener('click', () => approveNode(node.id));
    $('node-remove')?.addEventListener('click', () => deleteNode(node.id));

    document.querySelectorAll('[data-open-guest]').forEach((el) => {
      el.addEventListener('click', (e) => {
        e.preventDefault();
        state.guestTab = 'summary';
        selectView('guest', node.id, el.dataset.openGuest);
      });
    });
    document.querySelectorAll('[data-open-console]').forEach((el) => {
      el.addEventListener('click', () => {
        state.guestTab = 'console';
        selectView('guest', node.id, el.dataset.openConsole);
      });
    });
    document.querySelectorAll('[data-gact]').forEach((el) => {
      el.addEventListener('click', () => runGuestAction(node.id, el.dataset.gid, el.dataset.gact));
    });
  }

  // --- Guest View ---
  function updateGuestHeaderOnly() {
    const g = findGuest(state.selected.nodeId, state.selected.guestId);
    const badge = $('guest-status-badge');
    if (g && badge) {
      badge.textContent = g.status;
      badge.className = 'chip ' + (g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : ''));
    }
  }

  function renderGuestView() {
    const node = findNode(state.selected.nodeId);
    const g = findGuest(state.selected.nodeId, state.selected.guestId);
    if (!node || !g) {
      selectView(node ? 'node' : 'datacenter', node?.id || null);
      return;
    }

    if (g.settings_blocked) {
      $('main-content').innerHTML = `
        <div class="view-header"><div class="view-title">${icon('guest')}<h2>${esc(g.id)}</h2>
          <span class="chip chip-err">Settings unavailable</span></div></div>
        <div class="card"><h3>Guest actions paused</h3><p>${esc(g.last_error)}</p>
          <p>Other guests can continue running. Do not remove this guest’s folder.</p></div>`;
      return;
    }

    const stCls = g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : '');
    const isRunning = g.status === 'RUNNING';

    let tabBody = '';
    if (state.guestTab==='desktop' && g.appliance==='droidx'){
      tabBody='<div class="console-toolbar"><span id="uml-state">Connecting…</span><button class="btn" id="uml-terminal" hidden>Terminal</button><button class="btn" id="uml-dillo" hidden>Dillo</button><button class="btn" id="uml-notepad" hidden>Open Notepad (Wine)</button><button class="btn" id="uml-full">Full screen</button></div><div style="background:#101820;display:grid;place-items:center"><img id="uml-screen" draggable="false" tabindex="0" alt="Arch Linux desktop" style="width:min(100%,177.777vh);aspect-ratio:16/9;touch-action:none"></div>';
    } else if (state.guestTab === 'summary') {
      tabBody = renderGuestSummaryTab(node, g);
    } else if (state.guestTab === 'console') {
      tabBody = renderGuestConsoleTab(node, g);
    } else if (state.guestTab === 'logs') {
      tabBody = renderGuestLogsTab();
    } else if (state.guestTab === 'snapshots') {
      tabBody = renderGuestSnapshotsTab(node, g);
    }

    $('main-content').innerHTML = `
      <div class="view-header">
        <div class="view-title">
          ${icon('guest')}<h2>${esc(g.name)}</h2>
          <span id="guest-status-badge" class="chip ${stCls}">${esc(g.status)}</span>
          <span class="chip mono">${esc(g.appliance==='droidx'?'ARM64 User-Mode Linux':g.adapter)}</span>
          <span class="muted mono" style="font-size:12px">on ${esc(node.name)}</span>
        </div>
        <div class="toolbar">
          <button class="btn btn-success" id="g-start" ${isRunning || !node.online ? 'disabled' : ''}>Start</button>
          <button class="btn btn-secondary" id="g-stop" ${!isRunning || !node.online ? 'disabled' : ''}>Stop</button>
          <button class="btn btn-secondary" id="g-restart" ${!node.online ? 'disabled' : ''}>Restart</button>
          <button class="btn btn-secondary" id="g-clone" ${!node.online ? 'disabled' : ''}>Clone</button>
          <button class="btn btn-danger" id="g-delete" ${!node.online ? 'disabled' : ''}>Delete</button>
        </div>
      </div>

      <div class="tabs">
        <button class="tab ${state.guestTab === 'summary' ? 'active' : ''}" data-tab="summary">Summary</button>
        ${g.appliance==='droidx'?'<button class="tab '+(state.guestTab==='desktop'?'active':'')+'" data-tab="desktop">Desktop</button>':''}
        <button class="tab ${state.guestTab === 'console' ? 'active' : ''}" data-tab="console">Console</button>
        <button class="tab ${state.guestTab === 'logs' ? 'active' : ''}" data-tab="logs">Logs</button>
        <button class="tab ${state.guestTab === 'snapshots' ? 'active' : ''}" data-tab="snapshots">Snapshots</button>
      </div>

      <div id="guest-tab-body">${tabBody}</div>
    `;

    bindServiceActions();
    $('g-start')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'start'));
    $('g-stop')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'stop'));
    $('g-restart')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'restart'));
    $('g-clone')?.addEventListener('click', () => cloneGuest(node.id, g));
    $('g-delete')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'delete'));

    document.querySelectorAll('.tab').forEach((tab) => {
      tab.addEventListener('click', () => {
        const next = tab.dataset.tab;
        if (next === state.guestTab) return;
        closeConsoleWS();
        clearLogsTimer();
        state.guestTab = next;
        renderGuestView();
      });
    });

    if (state.guestTab === 'console') {
      initConsoleTab(node.id, g.id);
    } else if(state.guestTab==='desktop' && g.appliance==='droidx'){
      initDesktop(node.id,g.id);
    } else if (state.guestTab === 'logs') {
      initLogsTab(node.id, g.id);
    } else if (state.guestTab === 'snapshots') {
      initSnapshotsTab(node.id, g);
    }
  }

  // Check only the built-in Gitea endpoint through the authenticated agent.
  // Never send the controller session to a dedicated service origin.
  let lastCheck;
  async function checkGitea(button) {
    const key = button.dataset.checkGitea;
    const result = {key, label:'Checking…', pending:true};
    lastCheck = result;
    showCheck(button);
    try {
      const response = await fetch(button.dataset.health, {
        credentials:'same-origin', cache:'no-store', redirect:'error', signal:AbortSignal.timeout(6000)
      });
      if (!response.ok) result.label = 'HTTP ' + response.status;
      else {
        const report = await response.json();
        result.ok = report.status === 'pass';
        result.label = result.ok ? 'Gitea healthy on host' : 'Health check failed';
      }
    } catch { result.label = 'Check unavailable'; }
    result.pending = false;
    result.time = Date.now();
    const current = document.querySelector('[data-check-gitea]');
    if (lastCheck === result && current?.dataset.checkGitea === key) {
      showCheck(current);
      setTimeout(() => {
        const button = document.querySelector('[data-check-gitea]');
        if (lastCheck === result && button?.dataset.checkGitea === key) showCheck(button);
      }, 15000);
    }
  }

  function showCheck(button) {
    const status = button.previousElementSibling;
    const r = lastCheck;
    button.disabled = !!r?.pending;
    if (r.time && Date.now() - r.time >= 15000) {
      status.className = 'chip chip-warn';
      status.textContent = 'Stale · Checked ' + new Date(r.time).toLocaleTimeString();
      return;
    }
    status.className = 'chip ' + (r?.ok ? 'chip-ok' : r?.pending ? '' : 'chip-warn');
    status.textContent = r.label + (r.time ? ' · ' + new Date(r.time).toLocaleTimeString() : '');
  }

  function showPatchProgress(dialog,progress){
    const labels={checking:'Checking the installed version',downloading:'Downloading Gitea',
      backup:'Creating an encrypted recovery point',verifying:'Verifying the recovery point',
      installing:'Verifying and installing Gitea'};
    const output=dialog.querySelector('[data-patch-progress]');
    if(!output)return;
    const bar=document.createElement('progress');
    const label=labels[progress.phase]||'Preparing Gitea';
    bar.setAttribute('aria-label',label);
    let status=label;
    if(progress.phase==='downloading'&&progress.size>0){
      bar.max=progress.size;
      bar.value=progress.received;
      status+=' · '+formatBytes(progress.received)+' / '+formatBytes(progress.size);
    }
    output.replaceChildren(status,bar);
  }

  async function maintenance(node,id){
    const d=document.createElement('dialog');
    d.className='backup-dialog';
    document.body.appendChild(d);d.showModal();
    d.onclose=()=>d.remove();
    const update=async body=>{
      try{
        d.querySelectorAll('button').forEach(b=>b.disabled=true);
        if(body.action==='gitea-patch'){
          d.dataset.patchNode=node;
          d.dataset.patchInstance=id;
          showPatchProgress(d,{phase:'checking'});
        }
        const r=await api('POST','/api/v1/nodes/'+encodeURIComponent(node)+'/instances/'+encodeURIComponent(id)+'/recovery',body);
        delete d.dataset.patchInstance;
        const binary=r.Failed&&r.Rollback&&r.Binary?.Target?null:r.Binary;
        d.innerHTML=`<div class="modal-body"><h2>Startup and updates</h2>
          ${r.Failed&&r.Rollback?`<section class="binary-update" data-failure-recovery role="alert">
            <h3>Service failed to start or exited unexpectedly</h3>
            <p>Rolling back the launcher keeps all current data, including any changes made before the failure. Automatic updates will be disabled.</p>
            ${r.RestoreAt?'<p>To recover the previous data as well, choose Restore pre-update copy. The original guest stays unchanged.</p>':''}
          </section>`:''}
          ${binary?`<section class="binary-update"><h3>Gitea ${esc(binary.Installed)} · ARM64</h3>
            ${binary.Target?`<p>Optional compatibility patch to ${esc(binary.Target)} (105 MiB). This historical release is not the latest Gitea version.</p>
            <p>${binary.Configured?'A fresh encrypted recovery point must pass verification.':'Configure incremental backups first.'}
            ${binary.Stopped?'':'Stop Gitea before installing.'}</p>
            <p>Starting the new version may change the database. To revert, restore the pre-update copy on another port. Later changes stay with the upgraded server.</p>
            ${binary.CachedBytes>0?`<p data-cached-patch>${formatBytes(binary.CachedBytes)} of ${formatBytes(binary.TotalBytes)} cached on this worker. The complete file will be verified before installation.</p>`:''}
            <button class="btn btn-primary" data-binary-patch ${binary.Configured&&binary.Stopped?'':'disabled'}>${binary.CachedBytes>0?"Resume, back up and install":"Back up and install"} ${esc(binary.Target)}</button><output data-patch-progress role="status"></output>`:''}
            ${binary.RestoreAt?'<button class="btn" data-binary-restore>Restore Gitea pre-update copy</button>':''}
          </section>`:''}
          <h3>Startup and launcher</h3>
          <p>Automatic updates only install the launch script bundled with DroidVE.</p>
          <label><input data-boot type="checkbox" ${r.Boot?'checked':''}> Start when the worker starts</label><br>
          <label><input data-auto type="checkbox" ${r.Auto?'checked':''}> Automatically update the launcher while stopped</label>
          <p><button class="btn" data-save>Save settings</button></p>
          <output role="status">${esc(r.Detail)}</output>
          <div class="modal-footer">
          ${r.RestoreAt?'<button class="btn" data-recover-update>Restore pre-update copy</button>':''}
          ${r.Rollback?'<button class="btn" data-rollback>Roll back launcher</button>':''}
          ${r.Pending?'<button class="btn btn-primary" data-retry>Retry backup and install</button>':''}
          ${r.Available?`<button class="btn" data-apply>${r.Pending?'Approve once without backup':'Back up and install'}</button>`:''}
          <button class="btn" data-close>Close</button></div></div>`;
        d.querySelector('[data-close]').onclick=()=>d.close();
        if(binary?.Target)d.querySelector('[data-binary-patch]').onclick=()=>{
          if(confirm((binary.CachedBytes>0?'Reuse cached data and fetch any missing bytes for Gitea ':'Download Gitea ')+binary.Target+' from dl.gitea.com and install it after a verified backup? Recovery creates a separate copy.'))update({action:'gitea-patch',revision:binary.Revision});
        };
        if(binary?.RestoreAt)d.querySelector('[data-binary-restore]').onclick=()=>{
          d.close();
          recoveryDialog(node,{id},binary.RestoreAt);
        };
        d.querySelector('[data-save]').onclick=()=>update({action:'settings',boot:d.querySelector('[data-boot]').checked,auto:d.querySelector('[data-auto]').checked});
        if(r.RestoreAt)d.querySelector('[data-recover-update]').onclick=()=>{
          d.close();
          recoveryDialog(node,{id},r.RestoreAt);
        };
        if(r.Rollback)d.querySelector('[data-rollback]').onclick=()=>{
          if(confirm('Restore the previous launch script and disable automatic updates? Application data will stay unchanged.'))update({action:'rollback'});
        };
        if(r.Pending)d.querySelector('[data-retry]').onclick=()=>update({action:'apply',once:false,revision:r.Revision});
        if(r.Available)d.querySelector('[data-apply]').onclick=()=>{
          if(r.Pending&&!confirm('Install this launch script once without a new recovery point? This approval applies only to this attempt.'))return;
          update({action:'apply',once:r.Pending,revision:r.Revision,approval:r.Approval});
        };
      }catch(e){d.close();showToast(e.message,true)}
    };
    await update({action:'check'});
  }
  function bindServiceActions() {
    document.querySelectorAll('[data-related-guest]').forEach(b=>b.onclick=()=>selectView('guest',b.dataset.host,b.dataset.relatedGuest));
    document.querySelectorAll('[data-maintain]').forEach(b=>b.onclick=()=>maintenance(b.dataset.host,b.dataset.maintain));
    document.querySelectorAll('[data-copy-service]').forEach(button => {
      button.onclick = async () => {
        const url = button.dataset.copyService;
        try { await navigator.clipboard.writeText(url); showToast('Service address copied'); }
        catch { window.prompt('Copy service address', url); }
      };
    });
    const check = document.querySelector('[data-check-gitea]');
    if (!check) { lastCheck = null; return; }
    check.onclick = () => checkGitea(check);
    if (lastCheck?.key !== check.dataset.checkGitea)
      checkGitea(check);
    else showCheck(check);
  }

  function relatedServices(node,g) {
    const guests=node.instances||[];
    const links=client=>client.appliance==='immich'
      ? [['PostgreSQL','postgresql',client.postgres_id,client.env?.DVE_PG_PORT],['Redis','redis',client.redis_id,client.env?.DVE_REDIS_PORT]]
      : client.appliance==='open-webui'&&client.model_id ? [['Model server','llama-cpp',client.model_id,client.env?.DVE_MODEL_PORT]] : [];
    const button=target=>`<button class="btn btn-sm" data-host="${esc(node.id)}" data-related-guest="${esc(target.id)}">${esc(target.name)} · ${node.online?esc(target.status):'Host offline'}</button>`;
    const rows=links(g).map(([label,kind,id,port])=>{
      const target=id&&guests.find(x=>x.id===id&&x.appliance===kind);
      const valid=target&&target.ports?.length===1&&String(target.ports[0].guest)===String(port);
      const detail=valid?button(target):id?'Missing or changed':port?'Manual · port '+esc(port):'Unassigned';
      return `<div class="kv-row"><span class="kv-k">${label}</span><span class="kv-v">${detail}</span></div>`;
    });
    for(const client of guests){
      if(links(client).some(([,kind,id])=>id&&id===g.id&&kind===g.appliance))
        rows.push(`<div class="kv-row"><span class="kv-k">Used by</span><span class="kv-v">${button(client)}</span></div>`);
    }
    return rows.length?`<section data-dependencies><div class="stat-label">Related services</div>${rows.join('')}</section>`:'';
  }

  function renderGuestSummaryTab(node, g) {
    const portsHTML = (g.ports && g.ports.length > 0)
      ? g.ports.map((p) => {
          const label = `${esc(p.name || 'http')} · Guest port ${p.guest}${p.lan ? ` / LAN :${p.lan}` : ''}`;
          if (!node.online || g.status !== 'RUNNING') {
            return `<div class="kv-row">${label}<span class="muted">${node.online ? 'Service stopped' : 'Host offline'}</span></div>`;
          }
          if(p.name==='dns'&&p.lan){
            const status={listening:'Listening on TCP and UDP',disabled:'LAN forwarding disabled on this worker',unavailable:'LAN port unavailable. Check for a port conflict.'};
            const detail=Object.hasOwn(status,g.dns_forwarding)?status[g.dns_forwarding]:'Forwarding requested';
            return '<div class="kv-row">'+label+' · '+esc((p.protocol||'tcp').toUpperCase())+' · '+detail+'</div>';
          }
          if(p.protocol&&p.protocol!=='http')return '<div class="kv-row">'+label+' · '+esc(p.protocol.toUpperCase())+(p.lan?' · Forwarding requested':' · Loopback only')+'</div>';
          const svc = resolveServiceURL(node, g, p);
          const endpoint = new URL(svc.url, location.origin);
          // Keep the WebView's local link. Only the shared address follows Wi-Fi.
          if (state.lanAddress) endpoint.hostname = new URL(state.lanAddress).hostname;
          const localOnly = ['127.0.0.1','localhost','[::1]'].includes(endpoint.hostname);
          const address = state.lanAddress === '' || localOnly ? '' : endpoint.href;
          const health = g.appliance === 'gitea' && p.name === 'http';
          return `
            <div class="service-info">
              <strong>${label}</strong>
              ${health ? `<div><span class="chip" role="status">Checking…</span>
                <button class="btn btn-sm" data-check-gitea="${esc(svc.fallback + ':' + g.pid)}"
                  data-health="${esc(svc.fallback)}api/healthz">Check now</button></div>` : ''}
              <div class="mono">${esc(address || 'LAN unavailable')}</div>
              <div>
                <a class="btn btn-primary btn-sm" href="${esc(svc.url)}" target="_blank" rel="noopener">Open Service &#8599;</a>
                ${address ? `<button class="btn btn-sm" data-copy-service="${esc(address)}">Copy address</button>` : ''}
              </div>
            </div>
          `;
        }).join('')
      : g.appliance==='droidx'
        ? '<p>Open Desktop for Arch Linux or Console for a shell. This guest has no inbound port forwarding. Change the default account passwords on first use.</p>'
        : '<p class="muted">No service ports configured for this guest.</p>';

    return `
      <div class="kv-grid">
        <div class="panel">
          <div class="panel-header"><span>Guest Status</span>${g.update_notice?`<small>${esc(g.update_notice)}</small>`:""}<button class="btn btn-sm" data-maintain="${esc(g.id)}" data-host="${esc(node.id)}">Startup and updates</button></div>
          <div class="panel-body">
            <div class="kv-row"><span class="kv-k">Instance ID</span><span class="kv-v mono">${esc(g.id)}</span></div>
            <div class="kv-row"><span class="kv-k">Appliance</span><span class="kv-v">${esc(g.appliance || 'custom')}</span></div>
            <div class="kv-row"><span class="kv-k">Runtime Adapter</span><span class="kv-v mono">${esc(g.appliance==='droidx'?'ARM64 User-Mode Linux':g.adapter)}</span></div>
            <div class="kv-row"><span class="kv-k">Status</span><span class="kv-v">${esc(g.status)}</span></div>
            ${g.service_check ? `<div class="kv-row"><span class="kv-k">On device</span><span class="kv-v">${esc(serviceCondition(node,g).detail||serviceCondition(node,g).label)}</span></div>` : ''}
            <div class="kv-row"><span class="kv-k">PID</span><span class="kv-v mono">${g.pid || '-'}</span></div>
            <div class="kv-row" title="Visible guest processes. One fully used CPU core equals 100%."><span class="kv-k">CPU usage</span><span class="kv-v mono">${node.online && g.status==='RUNNING' && Number.isFinite(g.cpu_percent)?g.cpu_percent.toFixed(1)+'%':'—'}</span></div>
            <div class="kv-row"><span class="kv-k">Memory Usage</span><span class="kv-v mono">${formatMB(g.ram_mb)} (target ${formatMB(g.memory_target_mib)})</span></div>
            ${g.last_error ? `<div class="kv-row" data-guest-error><span class="kv-k">Last Error</span><span class="kv-v" style="color:var(--red)">${esc(g.last_error)}</span></div>` : ''}
          </div>
        </div>
        <div class="panel">
          <div class="panel-header"><span>Configuration &amp; Service Proxy</span></div>
          <div class="panel-body">
            ${relatedServices(node,g)}
            <div class="kv-row"><span class="kv-k">Rootfs Path</span><span class="kv-v mono">${esc(g.rootfs_path || '-')}</span></div>
            <div class="kv-row"><span class="kv-k">Command</span><span class="kv-v mono">${esc((g.command || []).join(' '))}</span></div>
            <div style="margin-top:12px">
              <div class="stat-label" style="margin-bottom:6px">Exposed Services</div>
              ${portsHTML}
            </div>
          </div>
        </div>
      </div>
    `;
  }

  // --- Interactive PTY Console ---
  function initDesktop(node,guest){
    const screen=$('uml-screen'),status=$('uml-state');
    const url='/api/v1/nodes/'+encodeURIComponent(node)+'/instances/'+encodeURIComponent(guest)+'/desktop';
    let seq=0,send=Promise.resolve(),pointer=null;
    const input=event=>{send=send.then(()=>api('POST',url,{event})).catch(()=>status.textContent='Input disconnected')};
    async function refresh(){
      if(!screen.isConnected)return;
      if(!document.hidden)try{
        const frame=await api('POST',url,{seq});
        for(const [app,btn] of launchers)btn.hidden=!frame[app] && !btn.disabled;
        if(frame.image){
          screen.src='data:image/jpeg;base64,'+frame.image;
          seq=frame.seq;
        }
        status.textContent=seq?'Connected · 1280 × 720':'Waiting for the Linux desktop…';
      }catch{status.textContent='Desktop unavailable'}
      setTimeout(refresh,document.hidden?1000:120);
    }
    const coords=e=>{
      const r=screen.getBoundingClientRect();
      return [Math.max(0,Math.min(1279,Math.floor((e.clientX-r.left)*1280/r.width))),Math.max(0,Math.min(719,Math.floor((e.clientY-r.top)*720/r.height)))];
    };
    screen.onpointerdown=e=>{
      if(pointer!==null||!seq)return;
      e.preventDefault();screen.focus();pointer=e.pointerId;screen.setPointerCapture(pointer);
      input([1,0,0,...coords(e),0,0]);
    };
    screen.onpointermove=e=>{if(pointer===e.pointerId)input([1,2,0,...coords(e),0,0])};
    screen.onpointercancel=screen.onpointerup=e=>{
      if(pointer===e.pointerId){input([1,1,0,...coords(e),0,0]);pointer=null}
    };
    screen.onwheel=e=>{e.preventDefault();input([3,0,0,...coords(e),0,-120*Math.sign(e.deltaY)])};
    const keys={Escape:1,Backspace:14,Tab:15,Enter:28,Space:57,ShiftLeft:42,ShiftRight:54,ControlLeft:29,ControlRight:97,AltLeft:56,AltRight:100,ArrowUp:103,ArrowDown:108,ArrowLeft:105,ArrowRight:106,Delete:111,MetaLeft:125,Minus:12,Equal:13,Slash:53,Period:52,Comma:51,Semicolon:39,Quote:40,Backquote:41,BracketLeft:26,BracketRight:27,Backslash:43};
    for(const [row,start] of [['1234567890',2],['QWERTYUIOP',16],['ASDFGHJKL',30],['ZXCVBNM',44]])
      [...row].forEach((ch,i)=>keys[(start===2?'Digit':'Key')+ch]=start+i);
    for(let i=1;i<=12;i++)keys['F'+i]=i<=10?58+i:76+i;
    const held=new Set();
    screen.onkeydown=screen.onkeyup=e=>{
      const key=keys[e.code];if(!key||!seq)return;
      e.preventDefault();if(e.repeat)return;
      const down=e.type==='keydown';
      if(down)held.add(key);else held.delete(key);
      input([2,down?0:1,0,key,0,0,0]);
    };
    screen.onblur=()=>{for(const key of held)input([2,1,0,key,0,0,0]);held.clear()};
    const launchers=['terminal','dillo','notepad'].map(app=>[app,$('uml-'+app)]).filter(([,btn])=>btn);
    for(const [app,note] of launchers){
    const label=note.textContent;
    note.onclick=async()=>{
      note.disabled=true;
      try{
        await api('POST',url,app==='notepad'?{notepad:true}:{launch:app});
        note.textContent='Launch requested…';
        screen.focus({preventScroll:true});
      }catch{note.textContent='Launcher unavailable'}
      setTimeout(()=>{note.disabled=false;note.textContent=label},5000);
    }
    };
    $('uml-full').onclick=()=>screen.parentElement.requestFullscreen();
    refresh();
  }

  function renderGuestConsoleTab(node, g) {
    return `
      <div class="console-wrap">
        <div class="console-toolbar">
          <div>
            <span class="chip" id="console-state">Connecting...</span>
            <span class="muted mono" style="margin-left:8px;font-size:11.5px">${esc(node.name)} / ${esc(g.name)} (PTY WebSocket)</span>
          </div>
          <div class="toolbar">
            <button class="btn btn-sm btn-secondary" id="con-ctrlc">Send Ctrl+C</button>
            <button class="btn btn-sm btn-secondary" id="con-clear">Clear</button>
            <button class="btn btn-sm btn-secondary" id="con-reconnect">Reconnect</button>
          </div>
        </div>
        <div id="console-screen" class="console-screen" tabindex="0"></div>
        <form id="console-line-form" class="console-input-bar">
          <input id="console-line-input" type="text" autocapitalize="off" autocorrect="off" spellcheck="false" placeholder="Type directly in terminal above, or enter a line here and press Enter..." autocomplete="off">
          <button type="submit" class="btn btn-primary btn-sm">Send Line</button>
        </form>
      </div>
    `;
  }

  // Keep the parser state across WebSocket frames, never the OSC payload.
  // systemd and modern shells send session metadata terminated by BEL or ST.
  function terminalText() {
    let mode='text';
    return chunk => {
      let text='';
      for(const ch of chunk) {
        if(mode==='string' || mode==='end') {
          if(ch==='\x07'||(mode==='end' && ch==='\\'))mode='text';
          else mode=ch==='\x1b'?'end':'string';
        } else if(ch==='\x1b')mode='escape';
        else if(mode==='escape'){
          if(']P^_X'.includes(ch))mode='string';
          else if(ch==='[')mode='csi';
          else if(ch>='0')mode='text';
        } else if(mode==='csi'){
          if(ch>='@' && ch<='~')mode='text';
        } else if(ch>=' ' || '\r\n\t'.includes(ch))text+=ch;
      }
      return text;
    };
  }

  function stripAnsi(str) {
    return terminalText()(str);
  }

  function appendConsoleOutput(chunk) {
    const screen = $('console-screen');
    if (!screen) return;
    // Normalize CRLF and handle basic backspace visually while keeping readable ANSI-stripped text
    let clean = chunk.replace(/\r\n/g, '\n');
    state.consoleBuffer += clean;
    if (state.consoleBuffer.length > 120000) {
      state.consoleBuffer = state.consoleBuffer.slice(-100000);
    }
    screen.textContent = state.consoleBuffer;
    screen.scrollTop = screen.scrollHeight;
  }

  function closeConsoleWS() {
    if (state.consoleWS) {
      try { state.consoleWS.close(); } catch {}
      state.consoleWS = null;
    }
  }

  function initConsoleTab(nodeId, guestId) {
    const screen = $('console-screen');
    const badge = $('console-state');
    if (!screen) return;

    const connect = () => {
      closeConsoleWS();
      const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
      const url = `${proto}//${location.host}/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/console`;
      badge.textContent = 'Connecting...';
      badge.className = 'chip chip-warn';

      const ws = new WebSocket(url);
      const decode = terminalText();
      state.consoleWS = ws;

      ws.onopen = () => {
        badge.textContent = 'Connected';
        badge.className = 'chip chip-ok';
        ws.send(JSON.stringify({ type: 'resize', cols: 120, rows: 32 }));
        screen.focus({preventScroll: true});
      };
      ws.onmessage = (ev) => {
        if (ws===state.consoleWS && typeof ev.data === 'string') {
          appendConsoleOutput(decode(ev.data));
        }
      };
      ws.onclose = () => {
        if (badge) {
          badge.textContent = 'Disconnected';
          badge.className = 'chip chip-err';
        }
      };
      ws.onerror = () => {
        if (badge) {
          badge.textContent = 'Error';
          badge.className = 'chip chip-err';
        }
      };
    };

    const sendRaw = (data) => {
      if (state.consoleWS && state.consoleWS.readyState === WebSocket.OPEN) {
        state.consoleWS.send(JSON.stringify({ type: 'input', data }));
      }
    };

    screen.addEventListener('keydown', (e) => {
      if (!state.consoleWS || state.consoleWS.readyState !== WebSocket.OPEN) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c' && window.getSelection()?.toString()) {
        return; // allow copy when text selected
      }
      let seq = null;
      if (e.ctrlKey && e.key.length === 1) {
        const code = e.key.toUpperCase().charCodeAt(0) - 64;
        if (code >= 1 && code <= 26) seq = String.fromCharCode(code);
      } else if (e.key === 'Enter') seq = '\r';
      else if (e.key === 'Backspace') seq = '\x7f';
      else if (e.key === 'Tab') seq = '\t';
      else if (e.key === 'Escape') seq = '\x1b';
      else if (e.key === 'ArrowUp') seq = '\x1b[A';
      else if (e.key === 'ArrowDown') seq = '\x1b[B';
      else if (e.key === 'ArrowRight') seq = '\x1b[C';
      else if (e.key === 'ArrowLeft') seq = '\x1b[D';
      else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) seq = e.key;

      if (seq !== null) {
        e.preventDefault();
        sendRaw(seq);
      }
    });

    screen.addEventListener('paste', (e) => {
      const txt = e.clipboardData?.getData('text');
      if (txt) {
        e.preventDefault();
        sendRaw(txt);
      }
    });

    $('console-line-form')?.addEventListener('submit', (e) => {
      e.preventDefault();
      const inp = $('console-line-input');
      sendRaw(inp.value + '\n');
      inp.value = '';
    });
    $('con-ctrlc')?.addEventListener('click', () => sendRaw('\x03'));
    $('con-clear')?.addEventListener('click', () => { state.consoleBuffer = ''; screen.textContent = ''; });
    $('con-reconnect')?.addEventListener('click', connect);

    connect();
  }

  // --- Logs Tab ---
  function renderGuestLogsTab() {
    return `
      <div class="panel">
        <div class="panel-header">
          <span>Guest Console Logs</span>
          <div class="toolbar">
            <label class="checkbox-inline" style="font-size:12px">
              <input id="logs-auto-toggle" type="checkbox" ${state.logsAuto ? 'checked' : ''}> Auto-refresh
            </label>
            <button class="btn btn-sm btn-secondary" id="logs-refresh">Refresh</button>
          </div>
        </div>
        <div class="panel-body">
          <div id="guest-log-box" class="log-box">${esc(state.logs || 'Loading logs...')}</div>
        </div>
      </div>
    `;
  }

  function clearLogsTimer() {
    if (state.logsTimer) {
      clearInterval(state.logsTimer);
      state.logsTimer = null;
    }
  }

  function initLogsTab(nodeId, guestId) {
    const fetchLogs = async () => {
      try {
        const res = await api('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/logs?tail=300`);
        state.logs = stripAnsi(res.logs || '(no logs yet)');
        const box = $('guest-log-box');
        if (box) {
          box.textContent = state.logs;
          box.scrollTop = box.scrollHeight;
        }
      } catch (err) {
        const box = $('guest-log-box');
        if (box) box.textContent = 'Error loading logs: ' + err.message;
      }
    };

    $('logs-refresh')?.addEventListener('click', fetchLogs);
    $('logs-auto-toggle')?.addEventListener('change', (e) => {
      state.logsAuto = e.target.checked;
      clearLogsTimer();
      if (state.logsAuto) state.logsTimer = setInterval(fetchLogs, 2500);
    });

    fetchLogs();
    clearLogsTimer();
    if (state.logsAuto) {
      state.logsTimer = setInterval(fetchLogs, 2500);
    }
  }

  // --- Snapshots Tab ---
  function modelServiceField(node,install=false){
    const choices=(node?.instances||[]).filter(g=>g.appliance==='llama-cpp'&&g.ports?.length===1);
    const running=choices.filter(g=>g.status==='RUNNING');
    const preferred=install&&running.length===1?running[0]:null;
    const hint=!install?'Start the model server first. Selecting a service updates the bundled launcher on the restored copy. Review saved connections inside Open WebUI.'
      : preferred?'The only running llama.cpp service is selected. You can change it before installation.'
      : running.length?'Choose a running model server on this host.'
      :'Start llama.cpp on this host first, or select the manual connection if your model server uses port 18001.';
    return `<label class="form-group">Local llama.cpp service<select name="modelId" ${install?'required':''}>
      ${install&&!preferred?'<option value="" disabled selected>Select a model server</option>':''}
      ${choices.map(g=>`<option value="${esc(g.id)}" ${preferred===g?'selected':''} ${install&&g.status!=='RUNNING'?'disabled':''}>${esc(g.name)} · ${esc(String(g.ports[0].guest))}${install&&g.status!=='RUNNING'?' · Not running':''}</option>`).join('')}
      <option data-loopback value="${install?'manual-loopback':''}" ${!install?'selected':''}>${install?'Manual':'Default'} loopback · 18001</option>
    </select></label><p>${hint}</p>`;
  }
  function photoRestoreFields(node){
    const select=(type,name,title)=>`<label class="form-group">${title}<select name="${name}">
      <option value="">Select a restored service</option>
      ${(node?.instances||[]).filter(g=>g.appliance===type&&g.ports?.length===1).map(g=>`<option value="${esc(g.id)}">${esc(g.name)} · ${esc(String(g.ports[0].guest))}</option>`).join('')}
    </select></label>`;
    return `<p>Restore PostgreSQL and Redis first. Choose their copies on this worker. Selecting the original services can change live data. The saved passwords must match.</p>
      ${select('postgresql','postgresId','PostgreSQL')}${select('redis','redisId','Redis')}`;
  }
  async function recoveryDialog(node,guest,requestedPoint){
    const path='/api/v1/nodes/'+encodeURIComponent(node)+'/instances/'+encodeURIComponent(guest.id)+'/recovery';
    const d=document.createElement('dialog');
    d.className='backup-dialog';
    d.innerHTML='<div class="modal-body"><h2>Incremental backups</h2><p>Encrypted recovery points live on this worker. Keep a separate export off the device. Scheduled backups require the service to be stopped. Running services are left online and the missed backup is reported.</p><form autocomplete="off"></form><output role="status"></output><button type="button" class="btn" data-close>Close</button></div>';
    document.body.appendChild(d);d.showModal();
    d.onclose=()=>d.remove();
    d.querySelector('[data-close]').onclick=()=>d.close();
    const form=d.querySelector('form'),out=d.querySelector('output');
    const call=async(body)=>{
      out.textContent='Working…';
      form.querySelectorAll('button').forEach(b=>b.disabled=true);
      try{
        const r=await api('POST',path,body);
        if(body.action==='restore'){
          form.replaceChildren();
          out.textContent='Created a stopped copy named '+r.name+'.';
          await refreshAll(false);
          return;
        }
        const points=r.points||[];
        if(requestedPoint&&!points.some(point=>point.At===requestedPoint)){
          form.replaceChildren();
          out.textContent='The pre-update recovery point is no longer available. Review retained points under Incremental backups.';
          return;
        }
        form.innerHTML=`
          <label class="form-group">Hours between backups (0 for manual only)<input name="hours" type="number" min="0" max="720" required value="${r.hours??0}"></label>
          <label class="form-group">Copies to retain (1–30)<input name="keep" type="number" min="1" max="30" required value="${r.keep??5}"></label>
          ${r.configured?`<button class="btn" value="policy">Save schedule</button>
          <button class="btn btn-primary" value="capture">Back up now</button>
          ${points.length?`<label class="form-group">Recovery point<select name="at">${points.map(p=>'<option value="'+esc(p.At)+'"'+(p.At===requestedPoint?' selected':'')+'>'+(p.BeforeUpdate?'Before launcher update · ':'')+esc(new Date(p.At).toLocaleString())+' · '+formatMB(p.Added/1048576)+' added</option>').join('')}</select></label>
          <label class="form-group">Password or Recovery Kit secret<input type="password" name="password" autocomplete="off"></label>
          <label class="form-group">Name for restored copy<input name="copy" placeholder="guest-copy"></label>
          <label class="form-group">New guest port (for services)<input type="number" min="1024" max="65535" name="port"></label>
          ${findGuest(node,guest.id)?.appliance==='open-webui'?modelServiceField(findNode(node)):''}
          ${findGuest(node,guest.id)?.appliance==='immich'?photoRestoreFields(findNode(node)):''}
          <button class="btn" value="verify">Test restore</button> <button class="btn" value="restore">Restore copy</button>`:'<p>No recovery points yet.</p>'}`:
          `<label class="form-group">New backup password<input type="password" name="password" minlength="16" maxlength="128" required autocomplete="new-password"></label>
          <label class="form-group">Confirm password<input type="password" name="repeat" required autocomplete="new-password"></label>
          <label class="form-group">Recovery Kit public key<input name="recipient" placeholder="age1…" required></label>
          <button type="button" class="btn" data-kit>Download new Recovery Kit</button>
          <button class="btn btn-primary" value="init">Enable backups</button>`}`;
        if(requestedPoint){
          for(const field of ['hours','keep'])form.elements[field].closest('label').remove();
          const select=form.elements.at;
          for(const option of select.options)option.disabled=option.value!==requestedPoint;
          form.querySelectorAll('button[value="policy"],button[value="capture"]').forEach(el=>el.remove());
          d.querySelector('h2').textContent='Restore pre-update copy';
          d.querySelector('p').textContent='Recover the previous launcher and its data in a separate stopped copy. The current service stays unchanged. Automatic updates and startup are off for the copy.';
        }
        const stamp=t=>t&&!t.startsWith('0001-')?new Date(t).toLocaleString():'Never';
        if(r.configured) {
          const note=document.createElement('p');
          note.className='muted';
          note.textContent='Weekly encrypted block check · '+stamp(r.lastAudit)+' · Last test restore · '+stamp(r.lastTrial)
            +(r.trialPoint&&!r.trialPoint.startsWith('0001-')?' from '+stamp(r.trialPoint):'')
            +'. Test restore uses temporary storage and leaves the original unchanged.';
          form.append(note);
        }
        out.textContent=[r.auditError,r.lastError,body.action==='verify'?'Test restore passed. Temporary copy removed.':''].filter(Boolean).join(' ');
        const kit=form.querySelector('[data-kit]');
        if(kit)kit.onclick=async()=>{
          try{
            const keys=await api('POST','/api/v1/recovery-kit',{});
            const a=document.createElement('a');
            a.href=URL.createObjectURL(new Blob([JSON.stringify(keys)],{type:'application/json'}));
            a.download='DroidVE-Recovery-'+keys.public.slice(-8)+'.json';
            a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000);
            form.elements.recipient.value=keys.public;
            out.textContent='Save the kit separately before enabling backups.';
          }catch(e){out.textContent=e.message}
        };
      }catch(e){out.textContent=e.message}
      finally{form.querySelectorAll('button').forEach(b=>b.disabled=false)}
    };
    form.onsubmit=e=>{
      e.preventDefault();
      const f=new FormData(form),action=e.submitter.value;
      const body={action,hours:Number(f.get('hours')),keep:Number(f.get('keep'))};
      if(action==='init'){
        if(f.get('password')!==f.get('repeat')){out.textContent='Passwords do not match.';return}
        Object.assign(body,{password:f.get('password'),recipient:f.get('recipient')});
      }
      if(['verify','restore'].includes(action)){
        if(action==='restore'&&f.get('modelId'))body.modelId=f.get('modelId');
        if(action==='restore'&&f.has('postgresId')){
          if(!f.get('postgresId')||!f.get('redisId')){out.textContent='Select both restored services.';return}
          Object.assign(body,{postgresId:f.get('postgresId'),redisId:f.get('redisId')});
        }
        if(requestedPoint && f.get('at')!==requestedPoint){out.textContent='Use Incremental backups to choose another point.';return}
        const key=f.get('password');
        if(!key||action==='restore'&&!f.get('copy')){out.textContent='Enter the unlock credential and a name for the copy.';return}
        Object.assign(body,{at:f.get('at'),password:key,kit:key.startsWith('AGE-SECRET-KEY-'),name:f.get('copy'),port:Number(f.get('port'))});
        form.elements.password.value='';
      }
      call(body);
    };
    await call({action:'status'});
  }
  async function encryptedExport(path){
    if(location.protocol!=='https:')return showToast('Open the HTTPS dashboard to encrypt a backup.',true);
    const dialog=document.createElement('dialog');
    dialog.className='backup-dialog';
    dialog.innerHTML='<form method="post" class="modal-body" autocomplete="off">'+
      '<h2>Encrypted backup</h2><p>Use a unique password. Either the password or your Recovery Kit can unlock this backup. Keep the kit separate.</p>'+
      '<label class="form-group">Backup password<input type="password" name="password" autocomplete="new-password" minlength="16" maxlength="128" required></label>'+
      '<label class="form-group">Confirm password<input type="password" name="confirmKey" autocomplete="new-password" required></label>'+
      '<label class="form-group">Recovery Kit public key<input name="recipient" required placeholder="age1…" pattern="age1[a-z0-9]{58}"></label>'+
      '<button class="btn" type="button" data-kit>Download new Recovery Kit</button>'+
      '<output role="status"></output><div class="modal-footer"><button class="btn" type="button" data-cancel>Cancel</button><button class="btn btn-primary" type="submit">Encrypt and download</button></div></form>';
    const form=dialog.querySelector('form'),status=dialog.querySelector('output');
    form.action=path;
    dialog.querySelector('[data-kit]').onclick=async e=>{
      const btn=e.currentTarget;
      btn.disabled=true;
      try{
        const kit=await api('POST','/api/v1/recovery-kit',{});
        const link=document.createElement('a');
        link.href=URL.createObjectURL(new Blob([JSON.stringify(kit,null,2)],{type:'application/json'}));
        link.download='DroidVE-Recovery-'+kit.public.slice(-8)+'.json';
        link.click();
        setTimeout(()=>URL.revokeObjectURL(link.href),30000);
        form.elements.recipient.value=kit.public;
        status.textContent='Confirm that the kit was saved before you continue.';
      }catch(err){status.textContent=err.message;btn.disabled=false}
    };
    form.onsubmit=e=>{
      if(form.elements.password.value!==form.elements.confirmKey.value){
        e.preventDefault();status.textContent='Passwords do not match.';return;
      }
      form.elements.confirmKey.disabled=true;
      setTimeout(()=>dialog.close(),100);
    };
    dialog.querySelector('[data-cancel]').onclick=()=>dialog.close();
    dialog.onclose=()=>dialog.remove();
    document.body.append(dialog);dialog.showModal();
  }

  function renderGuestSnapshotsTab(node, g) {
    const rows = state.snapshots.length === 0
      ? `<tr><td colspan="5" class="muted">No snapshots created yet. Creating a snapshot cleanly stops the guest and archives rootfs + data with SHA-256 verification.</td></tr>`
      : state.snapshots.map((s) => `
          <tr>
            <td><strong>${esc(s.name)}</strong><div class="muted mono" style="font-size:11px">${esc(s.id)}</div></td>
            <td>${esc(s.description || '-')}</td>
            <td class="mono">${formatBytes(s.size_bytes)}</td>
            <td class="mono" title="${esc(s.sha256)}">${esc((s.sha256 || '').slice(0, 16))}…</td>
            <td>
              ${state.lanAddress !== undefined ? '<span class="muted">Download on Mac</span>' :
                `<button type="button" class="btn btn-primary btn-sm" data-secure-export>Encrypt backup</button> <a class="btn btn-sm" download href="/api/v1/nodes/${encodeURIComponent(node.id)}/instances/${encodeURIComponent(g.id)}/snapshots/${encodeURIComponent(s.id)}/backup">Download unencrypted</a>`}
              <button class="btn btn-primary btn-sm" data-restore-snap="${esc(s.id)}">Restore</button>
            </td>
          </tr>
        `).join('');

    return `
      <div class="panel">
        <div class="panel-header">
          <span>Snapshots and recovery</span><button class="btn btn-secondary btn-sm" id="recovery-points">Incremental backups</button>
          <button class="btn btn-secondary btn-sm" id="snap-clone-btn">Clone Guest</button>
        </div>
        <div class="panel-body">
          <form id="form-create-snap" class="form-row" style="align-items:end">
            <div class="form-group" style="margin:0">
              <label for="snap-name">Snapshot Name</label>
              <input id="snap-name" type="text" placeholder="before-upgrade" required>
            </div>
            <div class="form-group" style="margin:0;display:flex;gap:8px;align-items:end">
              <div style="flex:1">
                <label for="snap-desc">Description (optional)</label>
                <input id="snap-desc" type="text" placeholder="Clean baseline">
              </div>
              <button type="submit" class="btn btn-primary">Take Snapshot</button>
            </div>
          </form>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header"><span>Snapshots (${state.snapshots.length})</span></div>
        <div class="panel-body" style="padding:0">
          <table class="data-table">
            <thead>
              <tr><th>Name / ID</th><th>Description</th><th>Size</th><th>SHA-256</th><th>Action</th></tr>
            </thead>
            <tbody id="snapshots-tbody">${rows}</tbody>
          </table>
        </div>
      </div>
    `;
  }

  function initSnapshotsTab(nodeId, guest) {
    const loadSnaps = async () => {
      try {
        const res = await api('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots`);
        if (state.selected.guestId !== guest.id || state.selected.nodeId !== nodeId) return;
        state.snapshots = res.snapshots || [];
        if (state.selected.type === 'guest' && state.selected.guestId === guest.id && state.selected.nodeId === nodeId && state.guestTab === 'snapshots') {
          $('guest-tab-body').innerHTML = renderGuestSnapshotsTab(findNode(nodeId), guest);
          bindSnapEvents();
        }
      } catch (err) {
        showToast('Failed to list snapshots: ' + err.message, true);
      }
    };

    const bindSnapEvents = () => {
      $('recovery-points').onclick=()=>recoveryDialog(nodeId,guest);
      document.querySelectorAll('[data-secure-export]').forEach(btn=>btn.onclick=()=>encryptedExport(btn.nextElementSibling.href));
      $('snap-clone-btn')?.addEventListener('click', () => cloneGuest(nodeId, guest));
      $('form-create-snap')?.addEventListener('submit', async (e) => {
        e.preventDefault();
        const name = $('snap-name').value.trim();
        const description = $('snap-desc').value.trim();
        try {
          if (guest.status === 'RUNNING' && !confirm('Stop this guest and take a snapshot? It will stay stopped until you start it.')) return;
          showToast('Creating snapshot...');
          await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots`, { name, description });
          showToast('Snapshot created');
          await refreshAll(false);
          loadSnaps();
        } catch (err) {
          showToast('Snapshot failed: ' + err.message, true);
        }
      });
      document.querySelectorAll('[data-restore-snap]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const snapId = btn.dataset.restoreSnap;
          if (!confirm(`Restore snapshot ${snapId}? Current guest filesystem will be replaced.`)) return;
          try {
            showToast('Restoring snapshot...');
            await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots/${encodeURIComponent(snapId)}/restore`);
            showToast('Snapshot restored');
            await refreshAll(true);
          } catch (err) {
            showToast('Restore failed: ' + err.message, true);
          }
        });
      });
    };

    bindSnapEvents();
    loadSnaps();
  }

  // --- Actions ---
  async function approveNode(nodeId) {
    try {
      await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/approve`);
      showToast('Node approved');
      await refreshAll(true);
    } catch (err) {
      showToast(err.message, true);
    }
  }

  async function deleteNode(nodeId) {
    if (!confirm(`Remove node ${nodeId} from cluster?`)) return;
    try {
      await api('DELETE', `/api/v1/nodes/${encodeURIComponent(nodeId)}`);
      showToast('Node removed');
      if (state.selected.nodeId === nodeId) selectView('datacenter');
      await refreshAll(true);
    } catch (err) {
      showToast(err.message, true);
    }
  }

  async function runGuestAction(nodeId, guestId, action) {
    if (action === 'delete' && !confirm(`Permanently delete guest ${guestId}?`)) return;
    try {
      if (action === 'delete') {
        await api('DELETE', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}`);
        showToast('Guest deleted');
        if (state.selected.guestId === guestId) {
          selectView('node', nodeId);
        }
      } else {
        await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/${action}`);
        showToast(`Guest ${action} succeeded`);
      }
      await refreshAll(true);
    } catch (err) {
      showToast(`${action} failed: ${err.message}`, true);
    }
  }

  async function cloneGuest(nodeId, guest) {
    const newName = prompt('Name for cloned guest:', guest.name + '-clone');
    if (!newName) return;
    try {
      showToast('Cloning guest...');
      const cloned = await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/clone`, { new_name: newName });
      showToast(`Cloned to ${cloned.name}`);
      await refreshAll(true);
    } catch (err) {
      showToast('Clone failed: ' + err.message, true);
    }
  }

  function importBackup(node) {
    const dialog = document.createElement('dialog');
    dialog.className = 'modal-dialog backup-dialog';
    dialog.innerHTML = `<form>
      <div class="modal-header"><h3>Restore backup on ${esc(node.name)}</h3></div>
      <div class="modal-body">
        <p>Restore a Linux service as a new, stopped guest. The original stays unchanged.</p>
        <p>Only use trusted backups. They include private data and executable files. A checksum detects damage but cannot prove who created the file.</p>
        <label class="form-group">Backup file <input type="file" accept=".dvebackup" required></label>
        <label class="form-group">Password for encrypted backup<input type="password" autocomplete="off" name="unlock" maxlength="128"></label>
        <label class="form-group">Or select Recovery Kit<input name="kit" type="file" accept=".json"></label>
        <label class="form-group">New guest name <input name="guest" pattern="[a-zA-Z0-9][a-zA-Z0-9_.\\-]{0,62}" required></label>
        <label class="form-group">New service port (ignored for shell guests)
          <input name="port" type="number" min="1024" max="65535" value="13002" required></label>
        <details><summary>Open WebUI model connection</summary>${modelServiceField(node)}</details>
        <details><summary>Immich database connections</summary>${photoRestoreFields(node)}</details>
        <output role="status"></output>
      </div>
      <div class="modal-footer"><button type="button" class="btn">Cancel</button>
        <button type="submit" class="btn btn-primary">Restore as new guest</button></div>
    </form>`;
    document.body.append(dialog);
    const form = dialog.querySelector('form');
    const status = form.querySelector('output');
    const file = form.querySelector('input');
    window.dveFilePicker(file, 'Choose backup');
    const port = form.elements.port;
    const occupied = new Set((node.instances||[]).flatMap(g => (g.ports||[]).flatMap(p=>[p.guest,p.lan])));
    while (occupied.has(+port.value) && +port.value<65535) port.stepUp();
    dialog.onclose = () => dialog.remove();
    dialog.oncancel = e => { if (form.inert) e.preventDefault(); };
    form.querySelector('[type=button]').onclick = () => dialog.close();
    form.onsubmit = async e => {
      e.preventDefault();
      const backup = file.files[0];
      if (!backup || backup.size<69 || backup.size>8*2**30+68+4*2**20) {
        status.textContent='Select a valid backup up to 8 GiB.'; return;
      }
      const params = new URLSearchParams({name:form.elements.guest.value,port:port.value});
      const pg=form.elements.postgresId.value,cache=form.elements.redisId.value;
      const model=form.elements.modelId.value;
      if(model&&(pg||cache)){status.textContent='Select connections for only one application.';return}
      if(model)params.set('modelId',model);
      if(pg||cache){
        if(!pg||!cache){status.textContent='Select both restored services.';return}
        params.set('postgresId',pg);params.set('redisId',cache);
      }
      form.inert = true;
      status.textContent='Uploading and verifying backup…';
      try {
        const headers={'Content-Type':'application/octet-stream'};
        const kit=form.elements.kit.files[0];
        let credential=form.elements.unlock.value;
        if(kit){
          if(kit.size>4096)throw Error('Invalid Recovery Kit');
          credential=JSON.parse(await kit.text()).secret;
          if(typeof credential!=='string'||!credential.startsWith('AGE-SECRET-KEY-'))throw Error('Invalid Recovery Kit');
          headers['X-DroidVE-Kit']='1';
        }
        if(credential){
          if(location.protocol!=='https:')throw Error('Use HTTPS for encrypted backups.');
          headers['X-DroidVE-Unlock']=btoa(String.fromCharCode(...new TextEncoder().encode(credential)));
        }
        const response = await fetch(`/api/v1/nodes/${encodeURIComponent(node.id)}/backups?${params}`,
          {method:'POST',headers,body:backup});
        const data = await response.json();
        if (!response.ok) throw new Error(data.error||'Restore failed');
        dialog.close();
        await refreshAll(false);
        selectView('guest',node.id,data.id);
        showToast(`Restored ${data.name}. Review settings before starting.`);
      } catch (error) {status.textContent=error.message;form.inert=false;}
    };
    dialog.showModal();
  }

  // --- Modals ---
  function servicePlan(node,name) {
    const app=state.appliances.find(a=>a.metadata.name===name);
    const req=app?.requirements||{};
    const automatic=name==='immich'&&$('photo-auto').checked;
    const deps=automatic?['postgresql','redis'].map(id=>state.appliances.find(a=>a.metadata.name===id)):[];
    const need=Math.max(1024,req.installFreeMiB||0)+deps.reduce((sum,a)=>sum+Math.max(1024,a?.requirements?.installFreeMiB||0),0);
    const extraRAM=deps.reduce((sum,a)=>sum+(a?.resources?.memoryTargetMiB||512),0);
    const memory=Number($('cg-mem').value)+extraRAM;
    const available=node?.ram_total_mb?Math.max(0,node.ram_total_mb-node.ram_used_mb):null;
    const port=Number($('cg-guest-port').value);
    const lan=Number($('cg-lan-port').value);
    const dns=['pihole','adguardhome'].includes(name);
    const ports=[port,lan,...(dns?[port+2151,Number($('dns-port').value)]:[])].filter(Boolean);
    const held=(node?.instances||[]).flatMap(g=>(g.ports||[]).flatMap(p=>[p.guest,p.lan]));
    const conflict=ports.find(p=>held.includes(p));
    const details=[];
    if(req.downloadBytes)details.push('Image download '+formatBytes(req.downloadBytes));
    details.push((req.installFreeMiB?'Estimated free space needed ':'Minimum free space ')+need+' MiB');
    if(node?.disk_total_mb)details.push(node.disk_free_mb+' MiB available');
    if(memory)details.push('RAM target '+memory+' MiB'+(automatic?' including '+extraRAM+' MiB for databases':'')+(available!==null?' ('+available+' MiB available)':''));
    if(port)details.push('Guest port '+port);
    if(dns&&port)details.push('DNS '+(port+2151)+' TCP/UDP');
    let reason='';
    if(node?.disk_total_mb && node.disk_free_mb<need)
      reason='Not enough storage. Free at least '+(need-node.disk_free_mb)+' MiB on this host.';
    else if(conflict)reason='Port '+conflict+' is already assigned. Choose a free port in Advanced settings.';
    else if(dns&&port>63384)reason='Choose a guest port below 63385 to leave room for DNS.';
    else if(new Set(ports).size!==ports.length)reason='Choose different guest and LAN ports.';
    else if(available!==null&&memory>available)reason='Memory target exceeds available RAM by '+(memory-available)+' MiB. Lower the target or stop another guest.';
    return {reason,description:details.join(' · ')};
  }

  function setInstallBusy(busy){
    const form=$('form-create-guest');
    const close=form.querySelector('[data-close="service-editor"]');
    close.textContent=busy?'Run in background':'Cancel';
    form.querySelectorAll('input,select,textarea').forEach(field=>{
      if(busy&&!field.disabled){
        field.dataset.installLocked='1';
        field.disabled=true;
      }else if(!busy&&field.dataset.installLocked){
        delete field.dataset.installLocked;
        field.disabled=false;
      }
    });
  }

  function openServiceEditor(defaultNodeId = null, defaultAppliance = '') {
    if(pendingInstall){
      $('service-editor').classList.remove('hidden');
      refreshInstallations();
      showToast('Installation in progress. '+pendingInstall.name);
      return;
    }
    const onlineNodes = state.nodes.filter((n) => n.online && n.approved);
    const nodeSel = $('cg-node');
    nodeSel.innerHTML = onlineNodes.length === 0
      ? '<option value="">No online nodes available</option>'
      : onlineNodes.map((n) => `<option value="${esc(n.id)}">${esc(n.name)} (${esc(n.arch)} · ${formatMB(n.ram_total_mb - n.ram_used_mb)} free)</option>`).join('');
    if (defaultNodeId && onlineNodes.some((n) => n.id === defaultNodeId)) {
      nodeSel.value = defaultNodeId;
    }

    const appSel = $('cg-appliance');
    appSel.innerHTML = '<option value="">Custom Guest</option>' +
      state.appliances.map((a) => `<option value="${esc(a.metadata.name)}">${esc(a.metadata.displayName || a.metadata.name)} (${esc(a.metadata.name)})</option>`).join('');

    const applyAppliance = (name) => {
      const needsPassword=['gitea','pihole','immich','grafana','nextcloud','redis','mosquitto','postgresql','syncthing','photoprism','code-server','filebrowser'].includes(name);
      $('fb-warning').hidden=name!=='filebrowser';
      $('dns-group').hidden=!['adguardhome','pihole'].includes(name);
      $('dns-port').disabled=!['adguardhome','pihole'].includes(name);
      $('dns-port').value='';
      $('photo-deps').disabled=$('photo-deps').hidden=name!=='immich';
      $('photo-db').hidden=name!=='postgresql';
      $('photo-db-check').checked=false; $('cg-auto').checked=false;
      $('photo-key').value='';
      document.querySelector('label[for="fb-password"]').textContent=name==='gitea'?'Password for server-admin (16–128 bytes) · Public sign-up disabled':name==='immich'?'PostgreSQL password':'Initial administrator password (16–128 bytes)';
      $('fb-password-group').hidden=!needsPassword;
      $('fb-password').value='';
      $('fb-password').disabled=!needsPassword;
      $('fb-password').required=needsPassword;
      const a = state.appliances.find((x) => x.metadata.name === name);
      const uml=name==='droidx';
      $('service-editor').querySelector('h3').textContent=uml?'New Guest · Arch Linux on ARM64 UML':'New Guest · Linux service';
      $('uml-details').hidden=!uml;
      $('wine-options').hidden=!uml; $('cg-wine').checked=false; $('cg-web').checked=false;
      $('form-create-guest').querySelector('[type=submit]').textContent=uml?'Install Arch Linux':'Create service';
      $('service-options').hidden=uml;
      $('cg-mem').min=uml?'512':'64';
      if(uml)$('cg-mem').max='4096';
      else $('cg-mem').removeAttribute('max');
      $('service-options').open=!a;
      if (!a) {
        $('cg-adapter').value='linux-pocketlinux';
        $('cg-name').value = 'guest-' + Math.floor(100 + Math.random() * 900);
        $('cg-command').value = '/bin/sh -i';
        $('cg-rootfs').value = '';
        $('cg-mem').value = 512;
        $('cg-guest-port').value = '';
        $('cg-lan-port').value = '';
        return;
      }
      $('cg-name').value = `${a.metadata.name}-${Math.floor(10 + Math.random() * 89)}`;
      $('cg-adapter').value = a.runtime.adapter || 'linux-pocketlinux';
      $('cg-command').value = (a.start.command || []).join(' ');
      $('cg-rootfs').value = a.image.url || a.image.local || '';
      $('cg-mem').value = a.resources.memoryTargetMiB || 512;
      const p0 = (a.ports && a.ports[0]) || null;
      $('cg-guest-port').value = p0 ? p0.guest : '';
      $('cg-lan-port').value = p0 && p0.lan ? p0.lan : '';
    };

    const photoMode=(reset)=>{
      const photo=appSel.value==='immich';
      const supported=photo&&findNode(nodeSel.value)?.capabilities?.includes('PHOTO_STACK');
      $('photo-setup').hidden=!supported;
      if(reset)$('photo-auto').checked=!!supported;
      const auto=photo&&$('photo-auto').checked;
      $('cg-start').disabled=auto;
      if(auto)$('cg-start').checked=true;
      if(photo){
        $('photo-deps').disabled=$('photo-deps').hidden=auto;
        $('fb-password-group').hidden=$('fb-password').disabled=auto;
        $('fb-password').required=!auto;
        if(auto)$('fb-password').value=$('photo-key').value='';
      }
    };
    $('photo-auto').onchange=()=>{photoMode(false);preview();};
    const showLimit=()=>{
      photoMode(true);
      const model=$('cg-model');
      model.hidden=model.disabled=appSel.value!=='open-webui';
      model.innerHTML=model.hidden?'':modelServiceField(findNode(nodeSel.value),true);
      preview();
    };
    const preview=()=>{
      const node=findNode(nodeSel.value);
      const plan=servicePlan(node,appSel.value);
      $('cg-plan').hidden=!node;
      $('cg-plan').textContent=plan.description;
      const reason=serviceLimit(node,appSel.value)||plan.reason;
      $('cg-error').textContent=reason;
      $('cg-error').classList.toggle('hidden',!reason);
    };
    for(const id of ['cg-guest-port','cg-lan-port','dns-port','cg-mem'])$(id).oninput=preview;
    nodeSel.onchange=showLimit;
    appSel.onchange = () => {applyAppliance(appSel.value);showLimit();};
    appSel.value = defaultAppliance || '';
    applyAppliance(appSel.value);

    showLimit();
    $('service-editor').classList.remove('hidden');
    $('service-editor').scrollTop=0;
    $('cg-name').focus({preventScroll:true});
  }

  async function generatePairing(requireApproval = false) {
    try {
      const res = await api('POST', '/api/v1/cluster/pairing', { require_approval: requireApproval });
      if (!$('modal-pairing').classList.contains('hidden')) {
        $('modal-pairing-body').innerHTML = renderPairingBlock(res);
        bindCopyButtons();
      }
    } catch (err) {
      showToast('Failed to generate pairing code: ' + err.message, true);
    }
  }

  function openPairingModal() {
    $('modal-pairing-body').textContent = 'Generating pairing code…';
    $('modal-pairing').classList.remove('hidden');
    const reqApproval = $('pairing-require-approval').checked;
    generatePairing(reqApproval);
  }

  // --- Event Wiring & Boot ---
  function bindGlobalEvents() {
    for (const [id, glyph, label] of [
      ['btn-theme','theme','Toggle theme'],['btn-logout','exit','Sign out'],['btn-refresh','refresh',''],
      ['nav-toggle','menu',''],['search-symbol','search',''],
      ['btn-add-node','node','Add Node']
    ]) $(id).innerHTML = icon(glyph) + label;
    const address=$('host-address');
    if(!address.textContent)address.textContent=location.origin;
    address.onclick=async e=>{
      if(address.getAttribute('href')!=='#')return;
      e.preventDefault();
      try{await navigator.clipboard.writeText(location.origin);showToast('Web address copied')}
      catch{window.prompt('Copy web address',location.origin)}
    };
    document.addEventListener('click',e=>{if(!e.target.closest('#host-actions summary'))$('host-actions').open=false});
    document.addEventListener('keydown',e=>{if(e.key==='Escape')$('host-actions').open=false});
    $('iso-open').innerHTML=icon('plus')+'New Guest';
    $('iso-open').title='New Guest';
    document.querySelector('.main-panel').append($('service-editor'));
    $('filter-tree').oninput = renderTree;
    $('nav-toggle').onclick = () => document.body.classList.toggle('show-inventory');
    window.addEventListener('dve-console-ended',e=>showToast(e.detail));
    $('main-content').onclick=e=>{
      const screen=e.target.closest('[data-screen]');
      if(screen){
        const g=state.localGuests.find(item=>item.id===screen.dataset.screen);
        if(g){selectView('local',state.localNode,g.id);window.dveScreen(g.id,g.name)}
        return;
      }
      const local=e.target.closest('[data-local-vm]');
      if(local)selectView('local',state.localNode,local.dataset.localVm);
      const manage=e.target.closest('[data-manage]');
      if(!manage)return;
      const guest=state.localGuests.find(g=>g.id===manage.dataset.manage);
      if(!guest)return;
      if(guest.native)return;
      $('iso-open').dataset.focus=guest.id;
      $('iso-open').click();
    };
    $('service-manage').onclick=()=>{
      const visible=document.body.classList.toggle('service-manage');
      $('service-manage').textContent=visible?'Close':'Manage';
      $('service-manage').setAttribute('aria-expanded',String(visible));
    };
    $('resource-tree').onclick = e => {
      const pin=e.target.closest('[data-pin]')?.dataset.pin;
      if(pin)return saveLayout(pin);
      const vm=e.target.closest('[data-local-vm]');
      if(vm){
        selectView('local',state.localNode,vm.dataset.localVm);
        return;
      }
      const branch = e.target.closest('[data-fold]');
      if (branch) {
        const key = branch.dataset.fold;
        if (folded.has(key)) folded.delete(key); else folded.add(key);
        renderTree();
        return;
      }
      const item = e.target.closest('[data-select]');
      if (item) {
        if(item.dataset.guest&&launchService(item.dataset.node,item.dataset.guest))return;
        state.guestTab = 'summary';
        selectView(item.dataset.select,item.dataset.node || null,item.dataset.guest || null);
      }
    };
    $('tasks-toggle').onkeydown = e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); $('tasks-toggle').click(); }
    };
    const mobile = matchMedia('(max-width: 760px), (max-height: 920px)');
    mobile.onchange = () => {
      $('tasks-drawer').classList.toggle('collapsed', mobile.matches);
      $('tasks-toggle').setAttribute('aria-expanded', !mobile.matches);
      document.body.classList.remove('show-inventory');
    };
    mobile.onchange();

    $('login-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      $('login-error').classList.add('hidden');
      try {
        await api('POST', '/api/v1/auth/login', {
          username: $('login-user').value.trim(),
          password: $('login-pass').value,
        });
        $('login-pass').value = '';
        hideLogin();
        await refreshAll(true);

      } catch (err) {
        $('login-error').textContent = err.message;
        $('login-error').classList.remove('hidden');
      }
    });

    const tokensPanel = $('modal-tokens');
    const tokenList = $('token-list');
    let tokenRequest = 0;
    async function showTokens() {
      const request = ++tokenRequest;
      tokensPanel.classList.remove('hidden');
      tokenList.textContent = 'Loading tokens…';
      tokensPanel.querySelector('button').focus();
      try {
        const tokens = await api('GET', '/api/v1/auth/tokens');
        if (request !== tokenRequest) return;
        tokenList.textContent = tokens.length ? '' : 'No API tokens issued.';
        for (const token of tokens) {
          const row = document.createElement('div');
          row.className = 'api-token-row';
          const info = document.createElement('div');
          const title = document.createElement('strong');
          title.textContent = token.name;
          const detail = document.createElement('div');
          detail.textContent = token.id + ' · ' + new Date(token.created_at).toLocaleString();
          info.append(title, detail);
          const revoke = document.createElement('button');
          revoke.className = 'btn btn-danger';
          revoke.textContent = 'Revoke';
          revoke.onclick = async () => {
            if (!confirm('Revoke API token ' + token.id + '? This cannot be undone.')) return;
            revoke.disabled = true;
            try {
              await api('DELETE', '/api/v1/auth/tokens/' + encodeURIComponent(token.id));
              row.remove();
              if (!tokenList.childElementCount) tokenList.textContent = 'No API tokens issued.';
            } catch (error) {
              revoke.disabled = false;
              detail.textContent = token.id + ' · ' + error.message;
            }
          };
          row.append(info, revoke);
          tokenList.append(row);
        }
      } catch (error) {
        if (request === tokenRequest) tokenList.textContent = error.message;
      }
    }
    $('btn-remote-access').addEventListener('click',accessDialog);
    $('btn-api-tokens').addEventListener('click', showTokens);
    document.addEventListener('keydown', e => {
      if (e.key === 'Escape' && !tokensPanel.classList.contains('hidden')) {
        tokensPanel.classList.add('hidden');
        $('host-actions').querySelector('summary').focus();
      }
    });
    $('btn-logout').addEventListener('click', async () => {
      await fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'same-origin' });
      showLogin();
    });

    $('btn-theme').addEventListener('click', () => {
      const html = document.documentElement;
      const next = html.dataset.theme === 'dark' ? 'light' : 'dark';
      html.dataset.theme = next;
      localStorage.setItem('droidve_theme', next);
    });

    const savedTheme = localStorage.getItem('droidve_theme');
    if (savedTheme) document.documentElement.dataset.theme = savedTheme;

    $('brand-home').addEventListener('click', () => selectView('datacenter'));
    $('btn-refresh').addEventListener('click', () => refreshAll(true));
    window.dveConfigureService=template=>openServiceEditor(null,template);
    $('btn-add-node').addEventListener('click', () => openPairingModal());
    $('btn-regen-pairing').addEventListener('click', () => generatePairing($('pairing-require-approval').checked));
    $('pairing-require-approval').addEventListener('change', () => generatePairing($('pairing-require-approval').checked));

    $('tasks-toggle').addEventListener('click', () => {
      $('tasks-toggle').setAttribute('aria-expanded', !$('tasks-drawer').classList.toggle('collapsed'));
    });

    document.querySelectorAll('.modal-close').forEach((btn) => {
      btn.addEventListener('click', () => {
        $(btn.dataset.close)?.classList.add('hidden');
      });
    });

    $('form-create-guest').addEventListener('submit', async (e) => {
      e.preventDefault();
      if(pendingInstall)return;
      const errBox = $('cg-error');
      errBox.classList.add('hidden');

      const nodeId = $('cg-node').value;
      if (!nodeId) {
        errBox.textContent = 'No online node selected. Onboard a node first.';
        errBox.classList.remove('hidden');
        return;
      }

      const target = findNode(nodeId);
      const problem = reason => {errBox.textContent=reason;errBox.classList.remove('hidden')};
      if (!target?.online) return problem('Select an online host.');
      const limitation=serviceLimit(target,$('cg-appliance').value);
      if(limitation)return problem(limitation);
      const plan=servicePlan(target,$('cg-appliance').value);
      if(plan.reason){
        $('service-options').open=true;
        return problem(plan.reason);
      }
      const cmdRaw = $('cg-command').value.trim();
      const cmd = cmdRaw ? cmdRaw.match(/(?:[^\s"]+|"[^"]*")+/g).map((s) => s.replace(/^"|"$/g, '')) : [];
      const ports = [];
      const gPort = parseInt($('cg-guest-port').value, 10);
      const lPort = parseInt($('cg-lan-port').value, 10);
      if (gPort > 0) {
        ports.push({ name: 'http', guest: gPort, lan: lPort > 0 ? lPort : 0 });
      }

      const payload = {
        name: $('cg-name').value.trim(),
        appliance: $('cg-appliance').value,
        adapter: $('cg-adapter').value,
        command: cmd,
        rootfs_source: $('cg-rootfs').value.trim(),
        memory_target_mib: parseInt($('cg-mem').value, 10) || 512,
        ports,
        start: $('cg-start').checked,
        auto_start: $('cg-auto').checked,
      };

      try {
        if(payload.appliance==='droidx'){
          payload.env={};
          if($('cg-wine').checked)payload.env.DVE_WINE='1';
          if($('cg-web').checked)payload.env.DVE_WEB='1';
        }
        if(['adguardhome','pihole'].includes(payload.appliance))payload.env={DVE_DNS_LAN:$('dns-port').value};
        if(!$('fb-password').disabled){
          if(!gPort||lPort>0)return problem('Select a guest port and leave the raw LAN port empty.');
          const portKey=payload.appliance==='gitea'?'GITEA_HTTP_PORT':'DVE_HTTP_PORT';
          payload.env={...payload.env,[portKey]:String(gPort),DVE_INITIAL_PASSWORD:$('fb-password').value};
        }
        if(payload.appliance==='open-webui'){
          const model=$('cg-model').querySelector('select').value;
          if(!model)return problem('Select a local model server.');
          if(!$('cg-model').querySelector('option:checked')?.hasAttribute('data-loopback')){
            const service=findGuest(nodeId,model);
            if(service?.appliance!=='llama-cpp'||service.status!=='RUNNING')return problem('The selected model server is no longer running.');
            payload.env={DVE_MODEL_ID:model};
          }
        }
        if(payload.appliance==='immich'&&$('photo-auto').checked)payload.photo_stack=true;
        else if(payload.appliance==='immich')Object.assign(payload.env,{DVE_PG_PORT:$('photo-pg').value,DVE_REDIS_PORT:$('photo-redis').value,DVE_REDIS_PASSWORD:$('photo-key').value});
        if(payload.appliance==='postgresql'&&$('photo-db-check').checked)payload.env.DVE_PHOTO_DB='yes';
        const submit=e.currentTarget.querySelector('[type=submit]');
        if(submit.disabled)return;
        submit.disabled=true;
        const label=submit.textContent;
        submit.textContent=payload.appliance==='droidx'?'Installing Arch Linux…':'Creating…';
        let inst;
        setInstallBusy(true);
        pendingInstall={nodeId,name:payload.name,photoStack:payload.photo_stack};
        try {
          inst = await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances`, payload);
        } finally {
          pendingInstall=null;
          setInstallBusy(false);
          refreshInstallations();
          submit.disabled=false;
          submit.textContent=label;
        }
        const background=$('service-editor').classList.contains('hidden');
        $('service-editor').classList.add('hidden');
        showToast(inst.start_error ? `Created ${inst.instance.name}. Start failed. ${inst.start_error}` : `Created guest ${inst.name || payload.name}`);
        $('fb-password').value=$('photo-key').value='';
        if(background)return;
        const previous=state.selected;
        await refreshAll(false);
        if(state.selected!==previous)return;
        state.guestTab = 'summary';
        selectView('guest', nodeId, inst.id || inst.instance?.id);
      } catch (err) {
        if($('service-editor').classList.contains('hidden')){
          $('fb-password').value=$('photo-key').value='';
          showToast('Installation failed. '+err.message);
          return;
        }
        errBox.textContent = err.message;
        errBox.classList.remove('hidden');
      }
    });
  }

  async function boot() {
    bindGlobalEvents();
    try {
      await api('GET', '/api/v1/auth/me');
      hideLogin();
      await refreshAll(true);

    } catch {
      showLogin();
    }
    state.refreshTimer = setInterval(() => {
      if (state.authenticated) refreshAll(true);
    }, 4000);
  }

  boot();
})();
