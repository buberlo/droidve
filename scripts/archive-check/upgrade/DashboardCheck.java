package de.droidve.app;

import android.app.Instrumentation;
import android.app.Presentation;
import android.content.Context;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.MediaRecorder;
import android.os.Bundle;
import android.webkit.*;
import java.io.*;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;

// Test APK only. The private virtual display never mirrors the tablet.
final class DashboardCheck {
    private final Instrumentation test;
    private WebView web;
    private Presentation window;
    DashboardCheck(Instrumentation test) {this.test=test;}

    private void waitFor(String stage,String expression) throws Exception {
        for(int i=0;i<120;i++){
            CompletableFuture<String> result=new CompletableFuture<>();
            test.runOnMainSync(()->web.evaluateJavascript(expression,result::complete));
            if("true".equals(result.get(3,TimeUnit.SECONDS)))return;
            Thread.sleep(200);
        }
        throw new AssertionError("WebView "+stage);
    }
    private void click(String selector) throws Exception {
        waitFor("click "+selector,"(()=>{const b=document.querySelector('"+selector+"');if(!b)return false;b.click();return true})()");
    }

    void run(File dir,String base,String token,String password,int udp) throws Exception {
        String origin=base.substring(0,base.indexOf("/api/"));
        byte[] leaf;
        try(InputStream in=new FileInputStream(new File(dir,"certs/server.crt"))){
            leaf=java.security.cert.CertificateFactory.getInstance("X.509").generateCertificate(in).getEncoded();
        }
        Context c=test.getTargetContext();
        MediaRecorder recorder=new MediaRecorder();
        VirtualDisplay display=null;
        File file=new File(dir.getParentFile(),"dashboard.mp4");
        try {
            recorder.setVideoSource(MediaRecorder.VideoSource.SURFACE);
            recorder.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4);
            recorder.setVideoEncoder(MediaRecorder.VideoEncoder.H264);
            recorder.setVideoSize(1600,1000);
            recorder.setVideoFrameRate(30);
            recorder.setVideoEncodingBitRate(3500000);
            recorder.setOutputFile(file.getPath());
            recorder.prepare();
            display=c.getSystemService(DisplayManager.class).createVirtualDisplay("Dashboard lab",1600,1000,200,
                recorder.getSurface(),DisplayManager.VIRTUAL_DISPLAY_FLAG_OWN_CONTENT_ONLY|DisplayManager.VIRTUAL_DISPLAY_FLAG_PRESENTATION);
            if(display==null||display.getDisplay().getDisplayId()==0)throw new AssertionError("private display");
            VirtualDisplay screen=display;
            CompletableFuture<Boolean> loaded=new CompletableFuture<>();
            test.runOnMainSync(()->{
                try {
                    window=new Presentation(c,screen.getDisplay(),R.style.Theme_DroidVE);
                    web=new WebView(window.getContext());
                    DashboardActivity.configureWebView(web);
                    web.setWebChromeClient(new WebChromeClient());
                    web.setWebViewClient(new WebViewClient(){
                        @Override public void onReceivedSslError(WebView view,SslErrorHandler handler,android.net.http.SslError error){
                            byte[] actual=android.net.http.SslCertificate.saveState(error.getCertificate()).getByteArray("x509-certificate");
                            if(error.getUrl().startsWith(origin+"/") && java.util.Arrays.equals(actual,leaf)
                                    && error.getPrimaryError()==android.net.http.SslError.SSL_UNTRUSTED)handler.proceed();
                            else handler.cancel();
                        }
                    });
                    window.setContentView(web);
                    window.show();
                    CookieManager.getInstance().setCookie(origin+"/","droidve_session="+token+"; Secure; HttpOnly; Path=/",ok->{
                        if(ok)web.loadUrl(origin+"/");
                        loaded.complete(ok);
                    });
                } catch(Throwable t){loaded.completeExceptionally(t);}
            });
            if(!loaded.get(8,TimeUnit.SECONDS))throw new AssertionError("cookie");
            waitFor("initial inventory","!!document.querySelector('[data-id=vm-gitea]')");
            recorder.start();
            Thread.sleep(1100);
            waitFor("attention","!!document.querySelector('[data-widget=alerts] [data-review-error=vm-ui]') && !document.querySelector('[data-widget=alerts] .home-clear')");
            click("[data-widget=alerts] [data-review-error=vm-ui]");
            waitFor("model error","document.querySelector('[data-guest-error]')?.textContent.includes('start Local model')");
            Thread.sleep(1500);
            click("[data-related-guest=vm-model]");
            waitFor("model consumers","!!document.querySelector('[data-related-guest=vm-ui]') && !document.querySelector('[data-guest-error]')");
            Thread.sleep(1100);
            click("[data-select=datacenter]");
            click("[data-edit=edit]");
            click("[data-edit=add-tasks]");
            click("[data-widget=tasks] [data-edit=width]");
            Thread.sleep(1000);
            click("[data-edit=save]");
            waitFor("save","!!document.querySelector('[data-edit=edit]')");
            waitFor("simulated LAN","(window.dveAddress('https://192.0.2.10:8443'),true)");
            click("#btn-remote-access");
            waitFor("direct route","document.querySelector('[data-direct]')?.textContent==='192.0.2.10:"+udp+"' && !document.querySelector('[data-peer-config]').open");
            click("[data-browser-route] summary");
            waitFor("LAN loss","(window.dveAddress(''),true)");
            waitFor("missing route","document.querySelector('[data-peer-endpoint]')?.textContent==='HOST:"+udp+"' && document.querySelector('[data-browser-route]').open");
            waitFor("LAN recovery","(window.dveAddress('https://192.0.2.11:8443'),true)");
            waitFor("new route","document.querySelector('[data-peer-endpoint]')?.textContent==='192.0.2.11:"+udp+"' && document.querySelector('[data-browser-route]').open");
            Bundle setup=new Bundle();
            setup.putString("dashboardReady",new java.net.URL(origin).getPort()+" "+password);
            test.sendStatus(2,setup);
            waitFor("remote revoke","!!document.querySelector('.access-dialog form') && !document.querySelector('[data-peer-config]')");
            click(".access-dialog [data-close]");
            waitFor("sync","!!document.querySelector('[data-widget=backups]') && !!document.querySelector('[data-pin][aria-pressed=true]')");
            waitFor("bounds","document.querySelector('#main-content').scrollWidth<=document.querySelector('#main-content').clientWidth+1");
            Thread.sleep(1800);
            waitFor("mark","(window.beforeDashboardReload=true)");
            test.runOnMainSync(()->web.reload());
            waitFor("reload","!window.beforeDashboardReload && document.readyState==='complete' && !!document.querySelector('[data-widget=backups]') && !!document.querySelector('[data-widget=tasks]:not(.wide)')");
            Thread.sleep(1500);
            click("[data-select=store]");
            waitFor("catalogue","document.querySelectorAll('.store-card').length===27");
            CompletableFuture<String> reports=new CompletableFuture<>();
            test.runOnMainSync(()->web.evaluateJavascript(
                "Array.from(document.querySelectorAll('.store-card'),c=>[c.dataset.app||(c.querySelector('#wg-access')?'wireguard':''),c.querySelector('.astra-report').dataset.result,c.querySelector('.astra-report p').textContent])",
                reports::complete));
            Bundle catalogue=new Bundle();
            catalogue.putString("storeReports",android.util.Base64.encodeToString(
                reports.get(5,TimeUnit.SECONDS).getBytes("UTF-8"),android.util.Base64.NO_WRAP));
            test.sendStatus(2,catalogue);
            waitFor("limited filter","(()=>{const s=document.querySelector('#store-result');s.value='Limited';s.dispatchEvent(new Event('change'));return document.querySelectorAll('.store-card:not([hidden])').length===6})()");
            click("[data-app=pihole] summary");
            Thread.sleep(1600);
            waitFor("reset filter","(()=>{const s=document.querySelector('#store-result');s.value='';s.dispatchEvent(new Event('change'));return document.querySelectorAll('.store-card:not([hidden])').length===27})()");
            click("[data-install=immich]");
            waitFor("automatic photo setup","document.querySelector('#photo-auto').checked && document.querySelector('#cg-plan').textContent.includes('RAM target 2048 MiB including 1024 MiB for databases') && document.querySelector('#fb-password').disabled");
            Thread.sleep(2000);
            click("#photo-auto");
            waitFor("manual photo setup","!document.querySelector('#photo-deps').disabled && document.querySelector('#cg-plan').textContent.includes('RAM target 1024 MiB') && !document.querySelector('#fb-password').disabled");
            Thread.sleep(1500);
            click("#service-editor .modal-close");
            click("[data-select=datacenter]");
            waitFor("return to dashboard","!!document.querySelector('[data-widget=backups]')");
            Thread.sleep(1100);
            recorder.stop();
            try(InputStream in=new FileInputStream(file)){
                byte[] bytes=new byte[12288];
                for(int n;(n=in.read(bytes))>0;){
                    Bundle block=new Bundle();
                    block.putString("dashboardFrame",android.util.Base64.encodeToString(bytes,0,n,android.util.Base64.NO_WRAP));
                    test.sendStatus(2,block);
                }
            }
        }finally{
            test.runOnMainSync(()->{if(window!=null)window.dismiss();if(web!=null)web.destroy();});
            if(display!=null)display.release();
            recorder.release();
        }
    }
}
