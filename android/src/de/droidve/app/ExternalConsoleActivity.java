package de.droidve.app;

import android.app.Activity;
import android.net.Uri;
import android.net.http.SslCertificate;
import android.net.http.SslError;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.ViewGroup;
import android.webkit.CookieManager;
import android.webkit.SslErrorHandler;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.Toast;
import java.security.cert.X509Certificate;
import java.util.Arrays;

/**
 * Full-screen dashboard console hosted on a secondary display.
 * Experimental: untested on USB-C DisplayPort hardware.
 */
public final class ExternalConsoleActivity extends Activity {
    private WebView web;
    private String selection;
    private String guestTab;
    private android.hardware.display.DisplayManager.DisplayListener displays;
    private int launchedDisplay = -1;

    static void bind(Activity host, WebView web, String selection, String guestTab) {
        final byte[][] cert = new byte[1][];
        web.setWebViewClient(client(host, web, selection, guestTab, cert));
        new Thread(() -> login(host, web, cert), "external-console-login").start();
    }

    private static WebViewClient client(Activity host, WebView web, String selection, String guestTab, byte[][] cert) {
        return new WebViewClient() {
            @Override public void onPageFinished(WebView view, String url) {
                openGuest(view, selection, guestTab);
            }

            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri uri = request.getUrl();
                return uri == null || !uri.toString().startsWith(LocalDashboard.ORIGIN + "/");
            }

            @Override public void onReceivedSslError(WebView view, SslErrorHandler handler, SslError error) {
                byte[] leaf = SslCertificate.saveState(error.getCertificate()).getByteArray("x509-certificate");
                if (error.getUrl() != null && error.getUrl().startsWith(LocalDashboard.ORIGIN + "/")
                        && error.getPrimaryError() == SslError.SSL_UNTRUSTED
                        && cert[0] != null && Arrays.equals(cert[0], leaf)) {
                    handler.proceed();
                } else {
                    handler.cancel();
                }
            }
        };
    }

    private static void login(Activity host, WebView web, byte[][] cert) {
        long deadline = SystemClock.elapsedRealtime() + 12000;
        while (!Thread.currentThread().isInterrupted() && SystemClock.elapsedRealtime() < deadline) {
            try {
                X509Certificate leafCert = LocalDashboard.certificate(host, "server.crt");
                leafCert.checkValidity();
                byte[] leaf = leafCert.getEncoded();
                String token = LocalDashboard.login(host, Prefs.getOrCreateLocalAdminPassword(host));
                host.runOnUiThread(() -> {
                    if (host.isFinishing() || host.isDestroyed()) return;
                    cert[0] = leaf;
                    CookieManager.getInstance().setCookie(LocalDashboard.ORIGIN,
                            "droidve_session=" + token + "; Secure; HttpOnly; SameSite=Strict; Path=/", ok -> {
                        if (!host.isFinishing() && !host.isDestroyed()) web.loadUrl(LocalDashboard.ORIGIN + "/");
                    });
                });
                return;
            } catch (Exception e) {
                SystemClock.sleep(350);
            }
        }
        if (!Thread.currentThread().isInterrupted()) host.runOnUiThread(() ->
                Toast.makeText(host, "Controller unavailable. Check node status.", Toast.LENGTH_LONG).show());
    }

    static void openGuest(WebView web, String selection, String guestTab) {
        if (web == null || selection == null || selection.isEmpty()) return;
        String tab = guestTab == null ? "console" : guestTab;
        web.evaluateJavascript("window.dveShowExternalGuest?.("
                + org.json.JSONObject.quote(selection) + ","
                + org.json.JSONObject.quote(tab) + ")", null);
    }

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        selection = getIntent().getStringExtra("selection");
        guestTab = getIntent().getStringExtra("guestTab");
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(0xff101820);
        web = new WebView(this);
        DashboardActivity.configureWebView(web);
        root.addView(web, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        setContentView(root);
        bind(this, web, selection, guestTab);
        launchedDisplay = ExternalDisplay.currentId(this);
        displays = ExternalDisplay.listen(this, available -> {
            if (launchedDisplay != android.view.Display.DEFAULT_DISPLAY
                    && ExternalDisplay.display(this, launchedDisplay) == null) {
                finish();
            }
        });
    }

    @Override public void onBackPressed() {
        finish();
    }

    @Override protected void onDestroy() {
        ExternalDisplay.unlisten(this, displays);
        if (web != null) web.destroy();
        super.onDestroy();
    }
}
