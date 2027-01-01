"""Offline Chrome tests for guest setup and remote inputs. No controller credentials required."""
import struct
from pathlib import Path
from playwright.sync_api import sync_playwright

static = Path(__file__).resolve().parents[1] / "core/internal/webui/static"


def check_windows_advice(page):
    page.click("#win-check summary")
    for cpu, expected in ((0xaa64, "ARM64 · Recommended"), (0x8664, "x64 · PocketNT"),
                          (0x14c, "x86 · PocketNT"), (0x1c4, "CPU type"),
                          ("managed", "Managed .NET"), ("dll", "This is a DLL"),
                          ("corrupt", "Cannot identify"), ("truncated", "Cannot identify")):
        wide = cpu != 0x14c
        sample = bytearray(512)
        sample[:2] = b"MZ"
        struct.pack_into("<I", sample, 60, 0xffffffff if cpu == "corrupt" else 64)
        struct.pack_into("<IHH", sample, 64, 0x4550, cpu if isinstance(cpu, int) else 0xaa64, 1)
        struct.pack_into("<HHH", sample, 84, 240 if wide else 224,
                         0x2002 if cpu == "dll" else 2, 0x20b if wide else 0x10b)
        struct.pack_into("<H", sample, 156, 2)
        if cpu == "managed":
            struct.pack_into("<I", sample, 196, 16)
            struct.pack_into("<I", sample, 312, 0x2000)
        page.set_input_files("#win-exe", {"name": "sample.EXE", "mimeType": "application/octet-stream",
                                          "buffer": bytes(sample[:60] if cpu == "truncated" else sample)})
        page.locator("#win-result").filter(has_text=expected).wait_for()
    assert page.evaluate("sent.length") == 0
    print("Local PE recommendations, managed code, unsupported CPU, DLL and invalid files passed")


def check_tablet_windows(browser):
    page = browser.new_page(user_agent="Mozilla/5.0 (Linux; Android 15; wv)")
    page.set_default_timeout(5000)
    page.route("https://127.0.0.1:8443/**", lambda route: route.fulfill(
        content_type="text/html", body='<button id="iso-open">New Guest</button><main class="main-panel"></main>'))
    page.goto("https://127.0.0.1:8443/")
    page.evaluate("window.fetch = async () => Response.json({machines:{},media:[],native:[]})")
    page.add_script_tag(path=static / "guest-screen.js")
    page.add_script_tag(path=static / "vm.js", type="module")
    page.click("#iso-open")
    page.click('[data-kind="session"]')
    page.select_option("#vm-system", "nt-scratch")
    for prepared in (False, True, False):
        page.evaluate("""ready => {
          window.dvePrepared = ready ? ['Windows apps'] : [];
          document.querySelector('#nt-pins [aria-label="Windows apps"]').click();
        }""", prepared)
        page.wait_for_function("text => document.querySelector('#nt-win-status').textContent === text",
                               arg="Ready" if prepared else "Setup required")
        assert page.eval_on_selector("#nt-win-file", "a => !a.hidden") == prepared
        assert page.eval_on_selector("#nt-win-open", "a => !a.hidden")
        assert page.get_attribute("#nt-win-open", "href") == "/launch/pocketnt"
        assert page.get_attribute("#nt-win-file", "href") == "/launch/windows-file"
    page.close()
    print("Simulated tablet setup, prepared Windows file picker and removal passed")


def check_storage(page):
    page.evaluate("""() => {
      window.sent = [];
      window.disks = ['USB-TEST'];
      window.fetch = async (path, req) => {
        if(path.endsWith('/media/check-debian')){
          if(Object.keys(JSON.parse(req.body)).join()!=='ISO')throw Error('Unexpected preflight payload');
          return new Promise(resolve=>window.finishCheck=digest=>resolve(Response.json(digest)));
        }
        if(req.method!=='GET'){
          sent.push(JSON.parse(req.body));
          return Response.json({error:'Test only'}, {status:409});
        }
        return Response.json({native:window.testNative||[],machines:{},media:['netinst.iso','other.iso'],available:true,
          storage:disks,architectures:{'netinst.iso':'aarch64'},kvmBlocks:{aarch64:''}});
      };
    }""")
    page.click("#iso-open")
    assert page.is_visible("#service-template")
    page.click('[data-kind="session"]')
    assert page.input_value("#vm-system") == "Windows 11 apps"
    check_windows_advice(page)
    page.select_option("#vm-system", "nt-scratch")
    page.evaluate("window.originalScreen = window.dveScreen; window.dveScreen = id => window.requested = id")
    for mode in ("shared", "connected", ""):
        page.evaluate("""mode => {
          window.testNative = [{id:'windows', status:'Running', console:mode}];
          document.querySelector('#nt-pins [aria-label="Windows apps"]').click();
        }""", mode)
        page.wait_for_function("hidden => document.querySelector('#nt-win-connect').hidden === hidden",
                               arg=mode != "shared")
        if mode == "shared":
            page.evaluate("document.querySelector('#nt-win-connect').click()")
            assert page.evaluate("window.requested") == "windows"
    page.evaluate("window.dveScreen = window.originalScreen; window.testNative = []")
    page.select_option("#vm-system","watchOS")
    assert not page.input_value("#win-exe") and not page.is_visible("#win-check")
    assert page.evaluate("dveConsoleProfiles.watchos.audio === true")
    assert "Digital Crown" in page.inner_text("#vm-advice") or "crown" in page.inner_text("#vm-advice")
    assert not page.is_visible("#vm-install")
    page.click('[data-kind="vm"]')
    assert page.input_value("#vm-system") == "linux"
    assert page.is_visible("#vm-install")
    for profile in ("Windows 11 x64", "Windows 11 ARM64"):
        page.select_option("#vm-system", profile)
        assert page.input_value("#vm-runtime") == "QEMU"
        assert page.is_visible("#vm-install")
        page.click("#guest-engine summary")
        page.select_option("#vm-runtime", "PocketNT")
        assert "Windows 11 apps" in page.inner_text("#session-guide")
        assert not page.is_visible("#vm-install")
        page.click('[data-kind="vm"]')
        page.evaluate("document.querySelector('#guest-engine').open=false")
    digest = "f4e05f67b5c74e3ff7b24c2a8f889960f9eb31fe0c1ac8513d27d5656958b6b3"
    page.select_option('[name="Mode"]', 'auto')
    assert page.is_disabled('#vm-form button')
    assert not page.is_visible('#vm-pass')
    page.select_option('[name="ISO"]', 'other.iso')
    page.evaluate("d => finishCheck(d)", digest)
    assert page.input_value('[name="Mode"]') == 'manual'
    assert not page.is_visible('#vm-pass')
    page.select_option('[name="Mode"]', 'auto')
    page.evaluate("finishCheck('wrong')")
    page.locator('#setup-check').filter(has_text='checksum mismatch').wait_for(timeout=3000)
    assert not page.is_visible('#vm-pass')
    page.select_option('[name="ISO"]', 'netinst.iso')
    page.select_option('[name="Mode"]', 'auto')
    page.evaluate("d => finishCheck(d)", digest)
    page.wait_for_selector('#vm-pass')
    assert page.is_enabled('#vm-form button')
    page.fill('#vm-pass input', 'test-only-password')
    print("Debian preflight rejects stale results and checksum mismatches before password entry")
    page.select_option('[name="Storage"]', "USB-TEST")
    assert page.input_value('#vm-pass input') == ''
    assert page.input_value('[name="Mode"]') == 'manual'
    page.evaluate("window.disks=[]")
    page.wait_for_function("document.querySelector('[name=Storage] option:checked').disabled")
    page.click("#vm-form button")
    assert "offline" in page.inner_text("#vm-manager output")
    assert page.evaluate("sent.length") == 0
    page.evaluate("window.disks=['USB-TEST']")
    page.wait_for_function("!document.querySelector('[name=Storage] option:checked').disabled")
    page.click("#vm-form button")
    assert page.evaluate("sent[0].Storage") == "USB-TEST"
    page.click("#vm-close")
    print("Selected USB disk stays selected while offline and on reconnect")


def check_controls(page):
    page.evaluate("""() => {
      window.packets=[];
      window.WebSocket=class {
        static OPEN=1;
        readyState=1;
        constructor(){window.remote=this}
        send(data){packets.push(Array.from(new Uint8Array(data)))}
        close(){this.readyState=3}
      };
    }""")
    for system in ("iOS", "iPadOS"):
        page.evaluate("""guest => {
          packets=[];
          dveScreen(guest.toLowerCase(), guest);
          remote.onmessage({data:Uint8Array.of(2).buffer});
        }""", system)
        assert not page.is_visible('[data-files]')
        page.click('[data-clip] summary')
        page.fill('[data-clip] textarea', 'Astra ✓')
        page.click('[data-paste]')
        assert page.is_disabled('[data-copy]') and f'Waiting for {system}' in page.inner_text('.guest-screen output')
        assert page.evaluate('packets') == [[5, *'Astra ✓'.encode()]]
        page.evaluate("remote.onmessage({data:Uint8Array.of(3,65).buffer})")
        assert page.input_value('[data-clip] textarea') == 'A'
        page.click('[data-copy]')
        assert page.is_disabled('[data-paste]') and f'Waiting for {system}' in page.inner_text('.guest-screen output')
        page.evaluate("remote.onmessage({data:Uint8Array.of(4,0).buffer})")
        assert page.is_enabled('[data-paste]') and 'unavailable' in page.inner_text('.guest-screen output')
        page.click('[data-copy]')
        page.click('[data-close]')
        assert page.input_value('[data-clip] textarea') == '' and page.is_enabled('[data-paste]')
    print("Clipboard-only grant, UTF-8, pending state, reply, rejection and disconnect passed")
    page.evaluate("packets=[]; dveScreen('ios','iOS'); remote.onmessage({data:Uint8Array.of(4).buffer})")
    assert not page.is_visible('[data-transfer]')
    page.once('dialog', lambda d: d.dismiss())
    page.click('[data-shutdown]')
    assert page.evaluate('packets') == []
    page.once('dialog', lambda d: d.accept())
    page.click('[data-shutdown]')
    assert page.evaluate('packets') == [[10]]
    assert page.is_disabled('[data-shutdown]')
    page.evaluate("dveScreen('ios','iOS'); remote.onmessage({data:Uint8Array.of(3).buffer})")
    assert not page.is_visible('[data-shutdown]')
    page.evaluate("dveScreen('windows','Windows'); remote.onmessage({data:Uint8Array.of(7).buffer})")
    assert not page.is_visible('[data-shutdown]')
    page.click('[data-close]')
    print("Shutdown requires a separate grant, confirmation and an Apple console")
    for desktop in ["windows", "macos"]:
        page.evaluate("""id => {
          packets=[];
          dveScreen(id,id);
          remote.onmessage({data:new Uint8Array([0]).buffer});
          document.querySelector('.guest-screen img').src='data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="640" height="360"></svg>';
        }""",desktop)
        assert not page.locator("[data-transfer]").is_visible()
        image = page.locator(".guest-screen img")
        image.click()
        image.click(button="right")
        page.mouse.wheel(0, 100)
        page.wait_for_function("packets.some(p=>p[0]===9)")
        page.keyboard.press("Control+a")
        page.keyboard.press("Meta+c")
        page.keyboard.press("Tab")
        page.keyboard.type("x")
        packets = page.evaluate("packets")
        assert [p[0] for p in packets] == [0, 1, 7, 9, 6, 6, 3, 4], packets
        assert packets[-4:] == [[6, 65], [6, 67], [3, 61], [4, 120]]
        page.click("[data-close]")
        assert page.evaluate("remote.readyState===3")
    for guest, codes in [("tvos",[111,122,21,19,20,22,66,62]), ("watchos",[19,20,66,111]),
                         ("ios",[122]), ("ipados",[122]), ("windows",[])]:
        page.evaluate("id=>{packets=[];dveScreen(id,id)}",guest)
        buttons=page.locator("[data-remote] button")
        assert buttons.count()==len(codes)
        for button in buttons.all():
            button.click()
        if guest=="tvos":
            page.keyboard.press("Home")
            page.keyboard.press("Space")
            codes+=[122,62]
        assert page.evaluate("packets")==[[3,c] for c in codes],guest
        page.click("[data-close]")
    print("Guest-specific remote controls and guest switching passed")
    print("Windows and macOS left/right click, wheel, Ctrl, Command, Tab and key packets passed")


def check_remote_layout(page):
    page.add_style_tag(path=static / "styles.css")
    page.add_style_tag(content=".main-panel{height:calc(100vh - 82px)}")
    page.evaluate("""() => {
        dveScreen('tvos','tvOS');
        remote.onmessage({data:new Uint8Array([0]).buffer});
        document.querySelector('.guest-screen img').src='data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="1920" height="1080"></svg>';
    }""")
    image = page.locator(".guest-screen img")
    remote = page.locator("[data-remote]")
    toggle = page.locator("[data-toggle-remote]")
    for w,h in [(1066,610),(390,844),(844,390)]:
        page.set_viewport_size(dict(width=w,height=h))
        assert remote.evaluate("r=>r.scrollHeight<=r.clientHeight && r.scrollWidth<=r.clientWidth")
        box = image.bounding_box()
        pad = remote.bounding_box()
        assert box["height"] > 150
        if w<h:
            assert box["y"]+box["height"]<=pad["y"]
        else:
            assert box["x"]+box["width"]<=pad["x"]
        image.click()
        assert image.bounding_box()==box
        toggle.click()
        assert not remote.is_visible()
        toggle.click()
        assert remote.is_visible()
    page.click("[data-close]")
    print("Remote keypad fits tablet, portrait and landscape with stable guest coordinates")


if __name__ == "__main__":
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel="chrome", headless=True)
        page = browser.new_page()
        page.set_default_timeout(9000)
        errors = []
        page.on("pageerror", lambda exc: errors.append(str(exc)))
        page.set_content('<button id="iso-open">New Guest</button><main class="main-panel"></main>')
        page.add_script_tag(path=static / "guest-screen.js")
        page.add_script_tag(path=static / "vm.js", type="module")
        check_tablet_windows(browser)
        check_storage(page)
        check_controls(page)
        check_remote_layout(page)
        assert not errors, errors
        browser.close()
