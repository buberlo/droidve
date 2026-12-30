package de.droidve.app;

import android.app.Activity;
import android.content.Intent;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.widget.TextView;
import android.net.Uri;
import android.net.http.SslCertificate;
import android.net.http.SslError;
import android.os.Bundle;
import android.os.SystemClock;
import android.webkit.CookieManager;
import android.webkit.SslErrorHandler;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;
import java.security.cert.X509Certificate;
import java.util.Arrays;

public final class DashboardActivity extends Activity {
    private WebView web;
    private Thread loader;
    private byte[] serverCert;

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        if (!Prefs.isLocalControllerMode(this) || !Prefs.isJoined(this)) {
            finish();
            return;
        }
        setContentView(R.layout.dashboard);
        web = findViewById(R.id.dashboard_web);
        web.setBackgroundColor(0xff1b3447);
        findViewById(R.id.dashboard_settings).setOnClickListener(v -> finish());
        findViewById(R.id.dashboard_copy).setOnClickListener(v -> {
            String url = updateAddress();
            if (url == null) return;
            getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("DroidVE", url));
            Toast.makeText(this, "Web interface URL copied", Toast.LENGTH_SHORT).show();
        });
        findViewById(R.id.dashboard_url).setOnClickListener(v -> findViewById(R.id.dashboard_copy).performClick());
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri uri = request.getUrl();
                if (uri.toString().startsWith(LocalDashboard.ORIGIN + "/")) return false;
                if ("https".equals(uri.getScheme()) && "127.0.0.1".equals(uri.getHost())
                        && uri.getPort() >= 20000 && uri.getPort() <= 20999) {
                    try {
                        startActivity(new Intent(Intent.ACTION_VIEW, uri));
                    } catch (android.content.ActivityNotFoundException e) {
                        Toast.makeText(DashboardActivity.this, "No web browser installed", Toast.LENGTH_SHORT).show();
                    }
                }
                return true;
            }

            @Override public void onReceivedSslError(WebView view, SslErrorHandler handler, SslError error) {
                // Only the exact private controller leaf previously checked by the native TLS client.
                byte[] leaf = SslCertificate.saveState(error.getCertificate()).getByteArray("x509-certificate");
                if (error.getUrl().startsWith(LocalDashboard.ORIGIN + "/")
                        && error.getPrimaryError() == SslError.SSL_UNTRUSTED
                        && serverCert != null && Arrays.equals(serverCert, leaf)) {
                    handler.proceed();
                } else {
                    handler.cancel();
                }
            }
        });
        loader = new Thread(this::connect, "dashboard-login");
        loader.start();
    }

    private String updateAddress() {
        String ip = NetworkUtils.getPreferredLanIp();
        String url = ip.equals("127.0.0.1") ? null : "https://" + ip + ":8443";
        TextView address = findViewById(R.id.dashboard_url);
        address.setText(url == null ? "Web UI · LAN unavailable" : "Web UI    " + url);
        findViewById(R.id.dashboard_copy).setEnabled(url != null);
        return url;
    }

    private final Runnable refreshAddress = new Runnable() {
        @Override public void run() {
            updateAddress();
            web.postDelayed(this, 5000);
        }
    };

    @Override protected void onResume() {
        super.onResume();
        if (web != null) refreshAddress.run();
    }

    @Override protected void onPause() {
        if (web != null) web.removeCallbacks(refreshAddress);
        super.onPause();
    }

    private void connect() {
        long deadline = SystemClock.elapsedRealtime() + 12000;
        while (!Thread.currentThread().isInterrupted() && SystemClock.elapsedRealtime() < deadline) {
            try {
                X509Certificate cert = LocalDashboard.certificate(this, "server.crt");
                cert.checkValidity();
                byte[] leaf = cert.getEncoded();
                String token = LocalDashboard.login(this, Prefs.getOrCreateLocalAdminPassword(this));
                runOnUiThread(() -> {
                    if (isFinishing() || isDestroyed()) return;
                    serverCert = leaf;
                    CookieManager.getInstance().setCookie(LocalDashboard.ORIGIN,
                            "droidve_session=" + token + "; Secure; HttpOnly; SameSite=Strict; Path=/", ok -> {
                        if (!isFinishing() && !isDestroyed()) web.loadUrl(LocalDashboard.ORIGIN + "/");
                    });
                });
                return;
            } catch (Exception e) {
                SystemClock.sleep(350);
            }
        }
        if (!Thread.currentThread().isInterrupted()) runOnUiThread(() -> {
            Toast.makeText(this, "Controller unavailable. Check node status.", Toast.LENGTH_LONG).show();
            finish();
        });
    }

    @Override protected void onDestroy() {
        if (loader != null) loader.interrupt();
        if (web != null) web.destroy();
        super.onDestroy();
    }
}
