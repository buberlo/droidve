"""Adapt pinned guest views to DroidVE's task, navigation and inventory."""
import re


def adapt_activity(text, name, apple):
    # Framework dialog captions otherwise inherit the tablet language.
    text = text.replace('android.R.string.cancel', '"Cancel"').replace('Button(android.R.string.ok,', 'Button("OK",')
    activity = name.removesuffix('.java')
    if activity=='AppLanguage' and apple:
        text=re.sub(r'static String saved\(Context c\) \{.*?\n    }', 'static String saved(Context c) { return "en-US"; }',text,flags=re.S)
        return text.replace('getString(GUEST_KEY, "")','getString(GUEST_KEY, "en-US")')
    if activity=='SettingsActivity' and apple:
        text=text.replace('if (current == Device.PHONE)\n                row(g, getString(R.string.clip_title)', 'row(g, getString(R.string.clip_title)')
        start=text.index('LocationLink.stop(this);', text.index('private void shutdownAll()'))
        marker='}, "shutdown-all").start();'
        end=text.index(marker,start)+len(marker)
        text=text[:start]+'AppleEntry.shutdown(this, null);'+text[end:]
        text=text.replace('row(g, getString(R.string.settings_language_app), AppLanguage.summary(this), v -> chooseLanguage());','')
    if activity=='Language' and not apple:
        return text.replace('return Build.VERSION.SDK_INT >= 33;', 'return false;')
    if activity=='Setup' and not apple:
        text=text.replace('    boolean working() {', '''    private volatile String phase = "Installing";
    String guestProgress() { return phase; }

    boolean working() {''')
        text=text.replace('        step = download ? 0 : 1;', '''        phase = download ? "Downloading 0" : "Verifying 0";
        step = download ? 0 : 1;''')
        text=text.replace('            int percent = (int) (at * 100 / of);', '''            int percent = (int) (at * 100 / of);
            phase = (line==0 ? "Downloading " : line==1 ? "Verifying " : "Installing ") + percent;''')
        return text.replace('image = language != null ? WindowsImage.of(language)', 'image = language != null && WindowsImage.of(language).part(activity)>0 ? WindowsImage.of(language)').replace('WindowsImage.of(activity.getResources().getConfiguration().getLocales().get(0))','WindowsImage.of("en")')
    if activity=='WindowsImage' and not apple:
        return text.replace(' + "/PocketNT";',' + "/DroidVE";')
    if activity=='ThemePrefs' and apple:
        return text.replace('return WatchSettings.mode(context, KEY, SYSTEM);','return de.droidve.app.GuestWorkspace.dark(context) ? DARK : LIGHT;')
    if activity=='PanelActivity' or activity=='AppsActivity':
        text=text.replace('Older.themed(base)','de.droidve.app.GuestWorkspace.themed(base)')
    if activity=='GuestFiles' and apple:
        marker='if (!device.ios()) {  // the iOS daemons and audio driver are built for iOS'
        if text.count(marker)!=1:
            raise ValueError('Check the watch audio driver installation point')
        return text.replace(marker, """if (device == Device.WATCH) {
            copyCached(c, "assets/audio-watch/iDroidAudio.driver/",
                    new File(root, "Library/Audio/Plug-Ins/HAL/iDroidAudio.driver"));
        }
        """+marker)
    if activity=='AudioLink' and apple:
        return text.replace('pcm.put(samples, 0, length);', """de.droidve.app.GuestScreen.pcm(track.getSampleRate(),track.getChannelCount(),
                track.getAudioFormat()==AudioFormat.ENCODING_PCM_FLOAT?32:16,samples,length);
        pcm.put(samples, 0, length);""")
    if activity=='Installer' and apple:
        return text.replace('private static File helperInfo(', 'static File helperInfo(')
    if activity=='GuestClipboard' and apple:
        text=text.replace('    private static int launch(', """    static String remote(Activity a,String text) throws Exception {
        Device device=Device.current(a);
        boolean mac=device==Device.MAC;
        if(!mac && !device.ios())return null;
        File home=device.home(a);
        byte[] reply=new byte[HEADER+(mac?MAC_LIMIT:LIMIT)];
        int n=mac?exchangeMac(home,text,reply):launch(a,home,text,reply);
        if(n<=0||Device.current(a)!=device)return null;
        return text.isEmpty()?new String(reply,HEADER,n-HEADER,StandardCharsets.UTF_8):text;
    }

    private static int launch(""")
    if activity == 'Kernel' and apple:
        return text.replace('static synchronized boolean running(Context c) {', '''
    static synchronized boolean inSession() {
        return process != null && process.isAlive() || reattached != null;
    }
    static synchronized boolean running(Context c) {''')
    if activity == 'PanelView' and not apple:
        return text.replace('    private void click(float x, float y, int button) {', """
    void remotePointer(float x, float y, int action) {
        if(link==null)return;
        if(action==7)click(x,y,MB_RIGHT);
        else {
            link.pointer((int)toDesktopX(x),(int)toDesktopY(y),0);
            link.wheel(action==8?120:-120);
        }
    }

    private void click(float x, float y, int button) {""")
    if activity == 'Session' and not apple:
        # Keep Android clipboard contents out of the web session.
        text=text.replace('finishAndRemoveTask()', 'finish()')
        text=text.replace('public void onClipboard(String text) {', """public void onClipboard(String text) {
        if(de.droidve.app.GuestScreen.sharing()){
            de.droidve.app.GuestScreen.guestCopy(text);
            return;
        }""")
        for method in ('void sendClipboard()', 'public void onImage(String line)'):
            text=text.replace(method+' {', method+' { if(de.droidve.app.GuestScreen.sharing())return;')
        return text
    if activity == 'GuestQuickActions':
        return text.replace('Intent.FLAG_ACTIVITY_NEW_TASK','Intent.FLAG_ACTIVITY_REORDER_TO_FRONT')
    if activity not in ('MainActivity','SettingsActivity','SetupActivity','PanelActivity','AppsActivity',
                        'ProgramActivity','WatchActivity','GuestClipboard'):
        return text
    # Keep Android's system pickers intact. Internal views all belong to the same task.
    text = text.replace('finishAndRemoveTask','finish')
    text = text.replace('Intent.FLAG_ACTIVITY_CLEAR_TASK','Intent.FLAG_ACTIVITY_NO_ANIMATION')
    text = text.replace('Intent.FLAG_ACTIVITY_NEW_TASK','Intent.FLAG_ACTIVITY_REORDER_TO_FRONT')
    text = text.replace('Intent.FLAG_ACTIVITY_NEW_DOCUMENT','Intent.FLAG_ACTIVITY_NO_ANIMATION')
    text = text.replace('Intent.FLAG_ACTIVITY_MULTIPLE_TASK','Intent.FLAG_ACTIVITY_NO_ANIMATION')
    text = text.replace('moveTaskToBack(true)', 'de.droidve.app.GuestWorkspace.home(this)')
    if apple:
        if activity in ('MainActivity','SetupActivity'):
            text = re.sub(r'(super\.onCreate\(\w+\);)',r'''\1
        android.content.Context dveContext = getApplicationContext();
        de.droidve.app.ModuleStatus.follow(dveContext, () -> {
            String id = Device.current(dveContext).system.toLowerCase(java.util.Locale.ROOT);
            if (DownloadService.installing()) return id + "/Installing " +
                (FirmwareInstall.status.done * 100 / Math.max(1L,FirmwareInstall.total()));
            if (DownloadService.running()) return id + "/Downloading " +
                (FirmwareDownload.status.done * 100 / Math.max(1L,FirmwareDownload.total(dveContext)));
            return Kernel.inSession() ? id + "/Running" : "";
        });''',text,count=1)
        if activity == 'SetupActivity':
            # The platform was already selected in the controller. Preserve Apple terms.
            text = text.replace('private Step step = Step.WELCOME;', 'private Step step = Step.DEVICE;')
            text = text.replace('back.setVisibility(n <= 0','back.setVisibility(n <= 1')
            text = text.replace('ImmersiveMode.attach(this, root)', 'null')
            text = text.replace('else if (bootRefused())', 'else if (!Kernel.hasFirmware(this) && FirmwareDownload.have(this) > 0) step = Step.FIRMWARE;\n        else if (bootRefused())')
            text = text.replace('title = text(root, "", 28, WHITE);','title = text(root, "", 21, WHITE);')
            text = text.replace('dp(32), pad, dp(16)','dp(14), pad, dp(22)')
            text = text.replace('text(body, getString(R.string.firmware_body,',
                                'text(body, getText(R.string.welcome_note), 13, GREY);\n        text(body, getString(R.string.firmware_body,')
        label = {'SetupActivity':'Installation','MainActivity':'Console','SettingsActivity':'Settings'}.get(activity)
        if label:
            text = text.replace('setContentView(root);', 'setContentView(de.droidve.app.GuestWorkspace.panel(this,root,Device.current(this).system,"'+label+'"));')
    else:
        if activity == 'ProgramActivity':
            text = text.replace('setTaskDescription(new ActivityManager.TaskDescription(w.title, w.icon));','')
        if activity == 'MainActivity':
            # Never cover the controller with a second launcher splash.
            start = text.index('        if (fresh) {')
            text = text[:start]+text[text.index('        if (setup != null) main.postDelayed',start):]
            text = text.replace('session.attach(this);','''session.attach(this);
        java.lang.ref.WeakReference<MainActivity> current = new java.lang.ref.WeakReference<>(this);
        Session runtime = session;
        de.droidve.app.ModuleStatus.follow(getApplicationContext(), () -> {
            MainActivity a = current.get();
            if (runtime.running()) return "windows/Running";
            return a != null && a.setup != null && a.setup.working() ? "windows/"+a.setup.guestProgress() : "";
        });''',1)
        for view,label in [('setup.view()','Installation'),('frame','Console'),('whole','Programs')]:
            text = text.replace('setContentView('+view+');','setContentView(de.droidve.app.GuestWorkspace.panel(this,'+view+',"Windows 11","'+label+'"));')
    if apple and activity=='MainActivity':
        # The iPhone home screen cannot follow a landscape tablet. Keep the
        # Android workspace wide and use the panel's own touch and HID transform.
        anchor='panel.setPortraitLocked(orientation =='
        if anchor not in text:
            raise ValueError('Missing Apple panel orientation hook')
        text=text.replace(anchor,'panel.setPortraitLocked(Device.current(this)==Device.PHONE || orientation ==')
        text = text.replace('app.getString(R.string.status_first_boot)',
                            'app.getString(R.string.status_first_boot).replace("iOS",Device.current(app).system)')
        text=text.replace('Device.current(this).system,"Console"));',"""Device.current(this).system,"Console",panel,new de.droidve.app.GuestScreen.Controls(){
            private final Device sharedDevice=Device.current(MainActivity.this);
            public void shutdown(){ AppleEntry.shutdown(MainActivity.this,sharedDevice); }
            private volatile Keyboard remoteKeys;
            public void displayBounds(android.graphics.RectF bounds){
                if(watch||mac||Device.current(MainActivity.this)==Device.PHONE)panel.screen(bounds);
            }
            private PanelLink dragging;
            public boolean mouse(float x,float y,int action){
                if(!mac)return false;
                PanelLink target=link;
                if(target==null||!panel.showsIos())return false;
                if(action>=7&&dragging!=null)return true;
                int buttons=action==7?2:action==0||action==2?1:0;
                if(action==0)dragging=target;
                target.pointer(System.nanoTime(),buttons,PanelLink.POINTER_ABSOLUTE,x,y);
                if(action==1)dragging=null;
                if(action==7)target.pointer(System.nanoTime(),0,PanelLink.POINTER_ABSOLUTE,x,y);
                if(action==8||action==9)target.wheel(action==8?-3f:3f,0f);
                return true;
            }
            public void shortcut(int vk){
                PanelLink target=link;
                if(!mac||target==null||!panel.showsIos())return;
                int usage=MacKeyMap.charUsage(MacKeyMap.charKey((char)(vk+32)));
                target.hidKey(PanelLink.PAGE_KEYBOARD,MacKeyMap.HID_LGUI,true);
                try{target.keyPair(PanelLink.PAGE_KEYBOARD,usage,true,usage,false);}
                finally{target.hidKey(PanelLink.PAGE_KEYBOARD,MacKeyMap.HID_LGUI,false);}
            }
            public boolean phoneHelperInstalled() throws Exception {
                Device device=Device.current(MainActivity.this);
                if(!device.ios())return false;
                java.io.File info=Installer.helperInfo(device.home(MainActivity.this));
                if(info==null)return false;
                return device==Device.PHONE || new String(java.nio.file.Files.readAllBytes(info.toPath()),
                        java.nio.charset.StandardCharsets.UTF_8).contains("<key>DroidVEPadClipboard</key>");
            }
            public void setupPhoneHelper(){
                Device device=Device.current(MainActivity.this);
                if(device.ios())Installer.manageHelper(MainActivity.this,device);
            }
            public String exchange(String value) throws Exception {
                return GuestClipboard.remote(MainActivity.this,value);
            }
            public boolean key(int value,boolean printable){
                if(link==null)return true;
                if(tv||watch){
                    if(printable||(tv&&!panel.showsIos()))return true;
                    if(tv){
                        int button=TvRemote.key(value);
                        if(button!=0)panel.tvPress(button);
                    }else if(value==66||value==111){
                        int usage=value==66?PanelLink.USAGE_HOME:PanelLink.USAGE_POWER;
                        PanelLink target=link;
                        target.key(usage,true);
                        new android.os.Handler(android.os.Looper.getMainLooper()).postDelayed(()->target.key(usage,false),100);
                    }else if((value==19||value==20)&&watchCase!=null)watchCase.spin(value==19,0);
                    return true;
                }
                if(mac){
                    if(!panel.showsIos())return true;
                    // LoginWindow uses the ABC layout. Option+hex commits four
                    // literal characters there. The web client sends ASCII keys.
                    int mapped=printable?MacKeyMap.charKey((char)value):MacKeyMap.androidKeyCodeToHid(value);
                    if(mapped==0)return true;
                    int usage=MacKeyMap.charUsage(mapped);
                    boolean shift=printable&&MacKeyMap.charShifted(mapped);
                    PanelLink target=link;
                    if(shift)target.hidKey(PanelLink.PAGE_KEYBOARD,MacKeyMap.HID_LSHIFT,true);
                    try{target.keyPair(PanelLink.PAGE_KEYBOARD,usage,true,usage,false);}
                    finally{if(shift)target.hidKey(PanelLink.PAGE_KEYBOARD,MacKeyMap.HID_LSHIFT,false);}
                    return true;
                }
                if(!Device.current(MainActivity.this).ios())return false;
                if(!printable&&value==122){panel.home();return true;}
                if(!printable&&value==62)return true;
                int key=printable?MacKeyMap.charKey((char)value):MacKeyMap.androidKeyCodeToHid(value);
                if(key==0)return false;
                Keyboard keys=link.keyboard;
                if(remoteKeys==null){
                    if(!keys.openScreenKeys(()->remoteKeys=null))return false;
                    remoteKeys=keys;
                }
                return keys.screenKey(MacKeyMap.charUsage(key),MacKeyMap.charShifted(key));
            }
            public void releaseKeys(){
                if(dragging!=null){
                    dragging.pointer(System.nanoTime(),0,0,0f,0f);
                    dragging=null;
                }
                Keyboard keys=remoteKeys;
                if(keys!=null)keys.closeScreenKeys();
            }
        }));""")
    if not apple and activity=='PanelActivity':
        text=text.replace('frame,"Windows 11","Console"));',"""frame,"Windows 11","Console",panel,new de.droidve.app.GuestScreen.Controls(){
            public String exchange(String value){
                if(value.isEmpty())return de.droidve.app.GuestScreen.copiedText();
                Link link=session.link();
                if(link==null)return null;
                link.clipboard(value);
                return value;
            }
            public void shortcut(int vk){
                Link link=session.link();
                if(link==null)return;
                link.key(0x11,true);
                try{link.press(vk);}finally{link.key(0x11,false);}
            }
            public void pointer(float x,float y,int action){panel.remotePointer(x,y,action);}
        }));""")
    return text
