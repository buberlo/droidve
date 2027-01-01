"""Offline regression checks for the service summary in Chrome."""
from pathlib import Path
from playwright.sync_api import sync_playwright

static = Path(__file__).resolve().parents[1] / 'core/internal/webui/static'
with sync_playwright() as pw:
    browser = pw.chromium.launch(channel='chrome', headless=True)
    page = browser.new_page(viewport={'width': 390, 'height': 820})
    page.route('https://localhost/**', lambda route: route.fulfill(
        content_type='text/html', body='<main id="main-content"></main><div id="toast"></div><a id="host-address"></a><div id="node-settings"></div><a hidden id="avf-settings" href="/host/virtualization"></a>'))
    page.goto('https://localhost/')
    page.add_style_tag(path=static / 'styles.css')
    page.clock.install()
    source = (static / 'app.js').read_text()
    page.add_script_tag(content=source.replace('  boot();', """
      window.testAccess=accessDialog;
      window.testDirect=address=>{
        const saved=state.lanAddress;
        state.lanAddress=address;
        try { return directEndpoint({dashboard:'10.210.77.1',address:'10.210.77.2',port:51820}); }
        finally { state.lanAddress=saved; }
      };
      window.testAlert=(status,online)=>{
        const original=layout;
        layout={widgets:[{id:'alerts'}]};
        const app={id:'ui',name:'Open <test>',status,last_error:'private diagnostic'};
        $('main-content').innerHTML=homeWidgets({id:'lab',online,instances:[app]},'','');
        layout=original;
      };
      window.testRelated=(mode)=>{
        const pg={id:'pg',name:'Database <test>',appliance:'postgresql',ports:[{guest:13400}],status:'RUNNING'};
        const client={id:'photos',name:'Photos',appliance:'immich',status:'STOPPED',env:{DVE_PG_PORT:'13400',DVE_REDIS_PORT:'13401'},postgres_id:mode==='replacement'?'old':'pg'};
        $('main-content').innerHTML=relatedServices({id:'one',online:mode!=='offline',instances:[pg,client]},mode==='reverse'?pg:client);
        bindServiceActions();
      };
      window.healthAt=(age,online=true,responding=true)=>serviceCondition({online},{status:'RUNNING',service_check:{responding,summary:'API responding',time:new Date(Date.now()-age).toISOString()}});
      window.decodeTerminal=terminalText();
      window.startDesktop=initDesktop;
      const node = {id:'test',online:true};
      const guest = {id:'g',pid:42,appliance:'gitea',status:'RUNNING',
          ports:[{name:'http',guest:13001}],service_urls:{http:'https://127.0.0.1:20000/'}};
      window.render = (address,changes={},online=true) => {
        window.dveAddress(address);
        $('main-content').innerHTML = renderGuestSummaryTab({...node,online},{...guest,...changes});
        bindServiceActions();
      };
    """))
    for address, expected in [
        ('https://192.168.178.50:8443', '192.168.178.50:51820'),
        ('https://192.168.178.51:8443', '192.168.178.51:51820'),
        ('https://127.0.0.1:8443', ''), ('https://localhost', ''),
        ('https://10.210.77.1:8443', ''), ('https://10.210.77.2', ''),
        ('https://[::1]', ''), ('', ''), ('invalid', ''),
    ]:
        assert page.evaluate('a=>testDirect(a)', address) == expected, address
    page.evaluate('''() => {
      window.grant={active:true,publicKey:'first',dashboard:'10.210.77.1',address:'10.210.77.2',
        remainingSeconds:300,port:51820,relayConnected:true,relayEndpoint:'relay.example:51831'};
      window.fetch=async()=>Response.json(grant);
      dveAddress('https://192.0.2.1:8443');
      return testAccess();
    }''')
    picker = page.locator('[data-endpoint]')
    endpoint = page.locator('[data-peer-endpoint]')
    assert endpoint.text_content() == 'relay.example:51831'
    picker.select_option('direct')
    page.locator('[data-peer-config] summary').click()
    assert endpoint.inner_text() == '192.0.2.1:51820'
    page.evaluate("dveAddress('')")
    page.clock.fast_forward(3100)
    assert endpoint.inner_text() == 'HOST:51820' and page.locator('[data-host-hint]').is_visible()
    page.evaluate("grant.publicKey='replacement'")
    page.clock.fast_forward(3100)
    assert endpoint.text_content() == 'relay.example:51831' and not endpoint.is_visible()
    page.locator('dialog [data-close]').click()
    print('PASS WireGuard endpoint selection')
    page.evaluate("""() => {
      window.calls = [];
      window.fetch = async (url, opts) => {
        calls.push([url,opts.credentials,opts.redirect]);
        if (window.fail) throw new Error('offline');
        return Response.json({status:window.bad ? 'fail' : 'pass'});
      };
      render('https://192.0.2.1:8443');
    }""")
    chunks = ['Ready\x1b]3008;machineid=', 'private\x1b', '\\Arch\x1b[0;', '32m Linux\x1b[0m\x1b]0;title\x07!']
    assert ''.join(page.evaluate('s=>decodeTerminal(s)', x) for x in chunks) == 'ReadyArch Linux!'
    print('PASS: split terminal escapes and private session metadata')
    status = page.locator('.service-info [role=status]')
    button = page.locator('[data-check-gitea]')
    copy = page.locator('[data-copy-service]')
    status.filter(has_text='healthy on host').wait_for(timeout=2000)
    assert page.evaluate('calls') == [['/proxy/test/g/13001/api/healthz','same-origin','error']]
    assert copy.get_attribute('data-copy-service') == 'https://192.0.2.1:20000/'
    assert page.locator('.service-info a').get_attribute('href') == 'https://127.0.0.1:20000/'
    page.clock.fast_forward(16000)
    assert 'Stale' in status.inner_text()
    page.evaluate("render('https://192.0.2.2:8443')")
    assert 'changed' in page.inner_text('#toast')
    assert copy.get_attribute('data-copy-service') == 'https://192.0.2.2:20000/'
    assert page.evaluate('calls.length') == 1
    page.evaluate('window.bad=true')
    button.click()
    status.filter(has_text='failed').wait_for(timeout=2000)
    page.evaluate('window.fail=true')
    button.click()
    status.filter(has_text='unavailable').wait_for(timeout=2000)
    page.evaluate("render('')")
    assert not copy.count()
    for changes in ["{status:'STOPPED'}", "{},false"]:
        page.evaluate("render('https://192.0.2.2:8443',"+changes+")")
        assert not button.count() and not copy.count() and not page.locator('.service-info a').count()
    page.evaluate("render('https://192.0.2.2:8443',{appliance:'custom'})")
    assert not button.count()
    page.evaluate("render('',{appliance:'droidx',ports:[]})")
    assert 'ARM64 User-Mode Linux' in page.locator('#main-content').inner_text()
    assert 'no inbound port forwarding' in page.locator('#main-content').inner_text()
    assert not page.locator('.service-info a').count()
    print('PASS: DroidX desktop runtime and network limitations')
    page.evaluate("""() => {
      document.querySelector('#main-content').innerHTML =
        '<button hidden class="btn" id="uml-dillo">Dillo</button><button hidden class="btn" id="uml-terminal">Terminal</button><span id="uml-state"></span><button hidden class="btn" id="uml-notepad"></button><button id="uml-full"></button><img tabindex="0" id="uml-screen">';
      window.requests=[];
      window.fetch=async (url,opts)=>{
        const body=JSON.parse(opts.body);
        if(body.notepad||body.launch) requests.push([url,body]);
        return Response.json({notepad:!!window.ready,dillo:!!window.linux,seq:0});
      };
      startDesktop('test','g');
    }""")
    launch=page.locator('#uml-notepad')
    assert not launch.is_visible()
    page.evaluate('window.ready=true')
    page.clock.fast_forward(500)
    launch.click(timeout=2000)
    assert page.evaluate('requests') == [['/api/v1/nodes/test/instances/g/desktop',{'notepad':True}]]
    launch.filter(has_text='Launch requested').wait_for(timeout=2000)
    assert launch.is_disabled() and page.evaluate("document.activeElement.id")== 'uml-screen'
    page.evaluate('window.ready=false')
    page.clock.fast_forward(6000)
    page.clock.fast_forward(500)
    assert not launch.is_visible()
    page.evaluate('window.linux=true')
    page.clock.fast_forward(500)
    assert not page.locator('#uml-terminal').is_visible()
    page.locator('#uml-dillo').click(timeout=2000)
    assert page.evaluate('requests.at(-1)') == ['/api/v1/nodes/test/instances/g/desktop',{'launch':'dillo'}]
    print('PASS: Linux launcher sends only the selected app identifier')
    print('PASS: Wine launcher availability, fixed request and desktop focus')
    print('PASS: LAN change, local link, stale state, failed probes, disabled endpoints and custom service')
    assert page.evaluate('healthAt(1000).ok && healthAt(1000).detail.includes("API responding")')
    assert page.evaluate('!healthAt(46000).ok && healthAt(46000).detail.includes("Stale")')
    assert page.evaluate('!healthAt(-60000).ok && !healthAt(1000,true,false).ok')
    assert page.evaluate('healthAt(1000,false).label==="Offline" && !healthAt(1000,false).detail')
    print('PASS: service check timestamp, clock skew, stale, offline and failed responses')
    page.evaluate("testRelated('normal')")
    for status,online,expected in [('STOPPED',True,1),('FAILED',True,1),('RUNNING',True,0),('STOPPED',False,0)]:
        page.evaluate('args=>testAlert(...args)',[status,online])
        alert=page.locator('[data-widget=alerts]')
        assert alert.locator('[data-review-error=ui]').count()==expected
        assert 'private diagnostic' not in alert.inner_text()
        if expected:
            assert 'Open <test> · Review error' in alert.inner_text()
            assert not alert.locator('.home-clear').count()
    print('PASS: Attention shows current guest errors without raw diagnostics')
    page.evaluate("testRelated('valid')")
    related=page.locator('[data-related-guest]')
    assert related.count()==1 and related.inner_text()=='Database <test> · RUNNING'
    assert 'Manual · port 13401' in page.inner_text('[data-dependencies]')
    page.evaluate("testRelated('replacement')")
    assert related.count()==0 and 'Missing or changed' in page.inner_text('[data-dependencies]')
    page.evaluate("testRelated('reverse')")
    assert related.get_attribute('data-related-guest')=='photos' and 'Used by' in page.inner_text('[data-dependencies]')
    page.evaluate("testRelated('offline')")
    assert 'Host offline' in related.inner_text()
    print('PASS: database links, reverse usage, offline and recycled port')
    store = browser.new_page()
    store.route("**/*", lambda route: route.abort())
    store.route("https://localhost/",lambda route:route.fulfill(content_type="text/html",body=(static / "index.html").read_text()))
    store.goto("https://localhost/")
    store.add_script_tag(content=source.replace("  boot();", """
      state.selected={type:'store'};
      astraLimits['fixture-only']='Synthetic host limitation';
      state.appliances=['fixture-only','pihole','debian'].map(name=>({metadata:{name},start:{},image:{},resources:{}, runtime:{adapter:'linux-pocketlinux',arch:'arm64'}}));
      window.testBackground=()=>{
        bindGlobalEvents();
        pendingInstall=null;
        openServiceEditor('one','debian');
        window.installCount=0;
        api=()=>new Promise(resolve=>{window.installCount++;window.finishInstall=resolve});
        window.currentView=()=>state.selected.type;
      };
      window.testModels=(number,install=true)=>{
        const instances=Array.from({length:3},(_,i)=>({id:'model-'+i,appliance:'llama-cpp',name:'Model '+i,status:i<number?'RUNNING':'STOPPED',ports:[{guest:18690+i}]}));
        const container=document.createElement('div');
        container.innerHTML=modelServiceField({instances},install);
        const select=container.querySelector('select');
        return [select.value,select.checkValidity(),select.querySelector('[value="model-2"]').disabled,select.selectedOptions[0].textContent];
      };
      window.busy=setInstallBusy;
      window.installStage=stage=>{
        pendingInstall={nodeId:'one',name:'test'};
        state.nodes[0].instances=stage?[{name:'test',status:'CREATING',installation:{
          layer:2,layers:7,size:1048576,received:stage===1?524288:1048576,unpacking:stage===2
        }}]:[];
        refreshInstallations();
      };
      window.photoStage=service=>{
            installStage(1);
            pendingInstall.photoStack=true;
            state.nodes[0].instances=[{name:'test-'+service,appliance:service,status:'CREATING',installation:{stage:'Installing Debian packages for '+service}}];
            refreshInstallations();
        };
      window.hidePhotoStage=()=>{pendingInstall.photoStack=false;refreshInstallations()};
      window.testStore=multi=>{
        state.nodes=[{id:'one',name:'Home',android_model:'NP05J',online:true,approved:true}];
        if(multi)state.nodes.push({id:'two',name:'NP05J',android_model:'Other',online:true,approved:true});
        if(multi)refreshStoreHosts();else renderMain();
      };
    """))
    assert store.evaluate("testModels(1)") == ['model-0',True,True,'Model 0 · 18690']
    for number in [0,2]:
        assert store.evaluate(f"testModels({number})")[:3] == ['',False,True]
    assert store.evaluate("testModels(1,false)")[:3]==['',True,False]
    print('PASS: single running llama.cpp selected, ambiguous choices require input, restore unchanged')
    store.evaluate("testStore(false)")
    assert store.text_content('#store-matches') == 'Showing 4 of 4 entries'
    store.fill('#filter-apps','Internet roaming')
    assert store.text_content('#store-matches').startswith('No matching apps')
    store.fill('#filter-apps','')
    store.select_option('#store-result','Failed')
    assert store.text_content('#store-matches') == 'Showing 1 of 4 entries'
    assert store.locator('.store-card:not([hidden])').count() == 1
    assert 'Synthetic host limitation' in store.text_content('.store-card:not([hidden])')
    store.select_option('#store-result','Limited')
    assert store.locator('.store-card:not([hidden])').filter(has_text='Internet roaming').count() == 1
    store.fill('#filter-apps','pihole')
    assert store.locator('.store-card:not([hidden])').count() == 1
    assert 'Port 53 is unavailable' in store.text_content('.store-card:not([hidden])')
    store.fill('#filter-apps','debian')
    assert store.locator('.store-card:not([hidden])').count() == 0
    store.fill('#filter-apps','')
    store.select_option('#store-result','')
    assert not store.is_disabled('[data-install="pihole"]')
    assert store.is_disabled('[data-install="fixture-only"]')
    assert not store.is_disabled('[data-install="debian"]')
    store.evaluate("testStore(true)")
    store.eval_on_selector('[data-install="fixture-only"]', "b=>b.click()")
    assert store.input_value("#cg-node") == "two"
    store.select_option("#cg-node", "one")
    assert "Synthetic host limitation" in store.text_content("#cg-error")
    store.select_option("#cg-appliance", "debian")
    assert not store.text_content("#cg-error")
    for service in ['postgresql','redis']:
        store.evaluate("service=>photoStage(service)",service)
        assert 'Installing Debian packages for '+service in store.text_content('#cg-progress')
        assert store.eval_on_selector('#cg-progress progress','p=>p.position')==-1
        store.evaluate('hidePhotoStage()')
        assert store.is_hidden('#cg-progress')
    store.evaluate("busy(true)")
    assert store.is_disabled('#cg-appliance') and store.is_disabled('#cg-node')
    assert store.inner_text('#form-create-guest .modal-close')=='Run in background'
    store.evaluate("busy(false)")
    assert store.is_enabled('#cg-appliance') and store.is_disabled('#fb-password')
    assert store.inner_text('#form-create-guest .modal-close')=='Cancel'
    store.evaluate("installStage(1)")
    for target in ['#cg-progress','#store-progress']:
        assert 'Downloading layer 2 of 7' in store.text_content(target)
        assert store.eval_on_selector(target+' progress','p=>p.position') == 0.5
    store.evaluate("installStage(2)")
    assert 'Unpacking' in store.text_content('#store-progress')
    assert store.eval_on_selector('#cg-progress progress','p=>p.position') == -1
    store.evaluate("installStage(0)")
    assert store.is_hidden('#cg-progress') and store.is_hidden('#store-progress')
    store.evaluate("testBackground()")
    store.evaluate("document.getElementById('form-create-guest').requestSubmit()")
    assert store.evaluate("window.installCount") == 1
    store.click('#form-create-guest .modal-close',timeout=2000)
    store.evaluate("finishInstall({id:'complete',name:'Debian'})")
    assert 'hidden' in store.get_attribute('#service-editor','class').split() and store.evaluate("currentView()")=='store'
    assert store.is_enabled('#cg-appliance') and 'Created guest' in store.inner_text('#toast')
    print("PASS: background completion keeps the active view")
    print("PASS: store and service editor layer transfer, unpacking and cleanup")
    print("PASS: renamed Astra, mixed inventory and service compatibility")
    browser.close()

# Use the shipped top bar to catch truncated Wi-Fi addresses and collisions
# at the inventory and tablet portrait breakpoints.
with sync_playwright() as pw:
    browser = pw.chromium.launch(channel='chrome', headless=True)
    page = browser.new_page()
    markup = (static / 'index.html').read_text().split('<!-- Main Body')[0]
    page.set_content(markup.replace('<link rel="stylesheet" href="/styles.css">','') +
                     '<div class="workspace"></div></div></body></html>')
    page.add_style_tag(path=static / 'styles.css')
    page.evaluate("""() => {
        document.body.classList.add('single-host');
        document.querySelector('#host-address').textContent='https://192.168.178.250:8443';
    }""")
    for width in (320, 390, 600, 601, 640, 706, 752, 760, 768, 950, 1024, 1280):
        page.set_viewport_size({'width':width,'height':900})
        assert page.evaluate("""() => {
            const link=document.querySelector('#host-address');
            const r=link.getBoundingClientRect();
            const btn=document.querySelector('#iso-open').getBoundingClientRect();
            const brand=document.querySelector('#brand-home').getBoundingClientRect();
            const body=document.querySelector('.workspace').getBoundingClientRect();
            return link.scrollWidth <= link.clientWidth && r.right<=innerWidth &&
                r.left>=0 && r.bottom<=body.top+1 &&
                (r.top>=btn.bottom || (r.right<=btn.left && r.left>=brand.right));
        }"""), f'Web address clipped or overlapping at {width}px'
    browser.close()
    print('PASS: full web address at 12 viewport widths')
