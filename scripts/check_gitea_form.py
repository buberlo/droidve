"""Submit the real dashboard form to an in-memory endpoint without a server."""
from pathlib import Path
from playwright.sync_api import sync_playwright

static = Path(__file__).resolve().parents[1] / 'core/internal/webui/static'
html = (static / 'index.html').read_text().split('<script')[0]
js = (static / 'app.js').read_text()
with sync_playwright() as pw:
    browser = pw.chromium.launch(channel='chrome', headless=True)
    page = browser.new_page()
    page.set_default_timeout(4000)
    page.on("pageerror", lambda e: print(e.stack[:300]))
    page.route('https://localhost/**', lambda r: r.fulfill(content_type='text/html', body=html))
    page.goto('https://localhost/')
    page.add_style_tag(path=static / 'styles.css')
    page.add_script_tag(content=js.replace('  boot();', """
      state.nodes=[{id:'node',name:'Lab',online:true,approved:true,arch:'arm64',capabilities:['GITEA_OWNER_SETUP'],
        ram_total_mb:8192,ram_used_mb:512,disk_free_mb:50000,instances:[]}];
      state.appliances=[{metadata:{name:'gitea'},runtime:{adapter:'linux-pocketlinux'},
        start:{command:['/opt/gitea/start-gitea.sh']},image:{},resources:{},
        ports:[{name:'http',guest:13001}]}];
      api=async(method,url,body)=>{window.sent={method,url,body};return {id:'sample'}};
      refreshAll=async()=>{};
      selectView=()=>{};
      bindGlobalEvents();
      openServiceEditor('node','gitea');
    """))
    assert 'server-admin' in page.locator('label[for=fb-password]').inner_text()
    assert page.input_value('#cg-lan-port') == ''
    page.fill('#fb-password', 'synthetic-owner-secret')
    page.click('#form-create-guest [type=submit]')
    page.wait_for_function('window.sent !== undefined')
    sent = page.evaluate('window.sent')
    assert sent['method'] == 'POST' and sent['url'].endswith('/node/instances')
    assert sent['body']['env'] == dict(GITEA_HTTP_PORT='13001', DVE_INITIAL_PASSWORD='synthetic-owner-secret')
    assert page.input_value('#fb-password') == ''
    print('Gitea form preserves owner password and port, then clears the field.')
    browser.close()
