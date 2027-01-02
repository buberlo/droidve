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
    static void configureWebView(WebView web) {
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.getSettings().setAllowContentAccess(false);
    }

    private WebView web;
    private final ConsoleFullscreen fullscreen = new ConsoleFullscreen(this);
    private String savePath;
    private static final String WINDOWS = "com.pocketnt.app.MainActivity";
    private android.hardware.display.DisplayManager.DisplayListener displays;
    private android.widget.Button external;

    private Intent windowsIntent() {
        return new Intent(Intent.ACTION_MAIN).setClassName(this, WINDOWS)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT);
    }

    private void openRuntime(Intent intent) {
        try {
            intent.addFlags(Intent.FLAG_ACTIVITY_NO_ANIMATION);
            web.evaluateJavascript("[document.documentElement.dataset.theme==='dark',window.dveInventory?.()||[]]", json -> {
                if (isFinishing() || isDestroyed()) return;
                try {
                    org.json.JSONArray snapshot=new org.json.JSONArray(json);
                    java.io.File theme=new java.io.File(getCacheDir(),"dark-dashboard");
                    if(snapshot.getBoolean(0))theme.createNewFile();
                    else theme.delete();
                    if(json.length()<65536)java.nio.file.Files.write(GuestWorkspace.inventory(this).toPath(),
                            snapshot.getJSONArray(1).toString().getBytes(java.nio.charset.StandardCharsets.UTF_8));
                } catch (java.io.IOException | org.json.JSONException ignored) {}
                startActivity(intent);
            });
        } catch (android.content.ActivityNotFoundException e) {
            Toast.makeText(this, "This build or Android version lacks this runtime", Toast.LENGTH_LONG).show();
        }
    }

    private void saveGuestFile(String path, Uri destination) {
        String cookie = CookieManager.getInstance().getCookie(LocalDashboard.ORIGIN);
        new Thread(() -> {
            javax.net.ssl.HttpsURLConnection conn = null;
            boolean saved = false;
            try {
                conn = LocalDashboard.connect(this, path);
                conn.setRequestMethod("POST");
                conn.setRequestProperty("Cookie", cookie);
                conn.setRequestProperty("X-DroidVE", "1");
                conn.setReadTimeout(30000);
                conn.setDoOutput(true);
                conn.setFixedLengthStreamingMode(0);
                conn.getOutputStream().close();
                long length = conn.getContentLengthLong();
                if (conn.getResponseCode() != 200 || length < 0 || length > (256L << 20))
                    throw new java.io.IOException("No guest file");
                try (java.io.InputStream in = conn.getInputStream();
                     java.io.OutputStream out = getContentResolver().openOutputStream(destination, "wt")) {
                    byte[] buf = new byte[65536];
                    while (length > 0) {
                        int n = in.read(buf, 0, (int) Math.min(buf.length, length));
                        if (n < 0) throw new java.io.EOFException();
                        out.write(buf, 0, n);
                        length -= n;
                    }
                    out.flush();
                }
                saved = true;
            } catch (Exception ignored) {
                // A failed provider write can leave a partial document.
            } finally {
                if (conn != null) conn.disconnect();
            }
            String message = saved ? "Guest file saved" : "Transfer failed. Check the guest helper and destination.";
            runOnUiThread(() -> Toast.makeText(this, message, Toast.LENGTH_LONG).show());
        }, "guest-file").start();
    }

    private android.webkit.ValueCallback<Uri[]> pending;
    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == 43 && result == RESULT_OK && data != null && data.getData() != null
                && "content".equals(data.getData().getScheme())) {
            Uri file = data.getData();
            try (android.database.Cursor cursor = getContentResolver().query(file,
                    new String[]{android.provider.OpenableColumns.DISPLAY_NAME}, null, null, null)) {
                if (cursor == null || !cursor.moveToFirst() || cursor.getString(0) == null
                        || !cursor.getString(0).toLowerCase(java.util.Locale.ROOT).endsWith(".exe")) {
                    Toast.makeText(this, "Choose a Windows .exe file", Toast.LENGTH_SHORT).show();
                    return;
                }
                openRuntime(windowsIntent().setAction(Intent.ACTION_VIEW)
                        .setDataAndType(file, "application/x-msdownload")
                        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
            } catch (RuntimeException e) {
                Toast.makeText(this, "PocketNT cannot open this file", Toast.LENGTH_LONG).show();
            }
            return;
        }
        if (request == 42 && savePath != null) {
            String path = savePath;
            savePath = null;
            if (result == RESULT_OK && data != null && data.getData() != null
                    && "content".equals(data.getData().getScheme())) saveGuestFile(path, data.getData());
        }
        if (request == 41 && pending != null) {
            pending.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result, data));
            pending = null;
        }
    }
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
        external = findViewById(R.id.dashboard_external);
        external.setOnClickListener(v -> showOnExternalDisplay());
        displays = ExternalDisplay.listen(this, available -> {
            if (external != null) external.setVisibility(available ? android.view.View.VISIBLE : android.view.View.GONE);
        });
        findViewById(R.id.dashboard_settings).setOnClickListener(v -> startActivity(
                new Intent(this, MainActivity.class).putExtra("showNode",true)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT)));
        findViewById(R.id.dashboard_copy).setOnClickListener(v -> {
            String url = updateAddress();
            if (url == null) return;
            getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("DroidVE", url));
            Toast.makeText(this, "Web interface URL copied", Toast.LENGTH_SHORT).show();
        });
        findViewById(R.id.dashboard_url).setOnClickListener(v -> findViewById(R.id.dashboard_copy).performClick());
        configureWebView(web);
        web.setWebChromeClient(new WebChromeClient() {
            @Override public void onShowCustomView(android.view.View view, CustomViewCallback callback) {
                fullscreen.show(view, callback);
            }

            @Override public void onHideCustomView() {
                fullscreen.hide();
            }

            @Override public boolean onShowFileChooser(WebView view,
                    android.webkit.ValueCallback<Uri[]> callback, FileChooserParams params) {
                if (!view.getUrl().startsWith(LocalDashboard.ORIGIN + "/")) return false;
                if (pending != null) pending.onReceiveValue(null);
                pending = callback;
                startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT)
                    .addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"), 41);
                return true;
            }
        });
        web.setWebViewClient(new WebViewClient() {
            @Override public void onPageFinished(WebView view, String url) {
                refreshGuests();
                navigateInventory();
                updateAddress();
            }

            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri uri = request.getUrl();
                if (request.isForMainFrame() && request.hasGesture() && view.getUrl() != null
                        && view.getUrl().startsWith(LocalDashboard.ORIGIN + "/")) {
                    String target = uri.toString();
                    if (target.startsWith(LocalDashboard.ORIGIN + "/save-guest/")) {
                        String file = target.substring(LocalDashboard.ORIGIN.length() + 12);
                        if (savePath == null && file.matches("[a-f0-9]{16}/[A-Za-z0-9][A-Za-z0-9._-]{0,149}")) {
                            savePath = "/api/v1/vms/" + file.substring(0, 16) + "/exchange/receive/" + file.substring(17);
                            startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT)
                                    .addCategory(Intent.CATEGORY_OPENABLE).setType("application/octet-stream")
                                    .putExtra(Intent.EXTRA_TITLE, file.substring(17)), 42);
                        }
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/host/virtualization")) {
                        ProtectedGuest.show(DashboardActivity.this);
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/host/settings")) {
                        findViewById(R.id.dashboard_settings).performClick();
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/host/copy")) {
                        findViewById(R.id.dashboard_copy).performClick();
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/launch/windows-file")) {
                        startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT)
                                .addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"), 43);
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/launch/pocketnt")) {
                        openRuntime(windowsIntent());
                        return true;
                    }
                    if (target.equals(LocalDashboard.ORIGIN + "/launch/apple-settings")) {
                        openRuntime(new Intent().setClassName(DashboardActivity.this, "dev.idroid.panel.SettingsActivity"));
                        return true;
                    }
                    String stopApple = LocalDashboard.ORIGIN + "/shutdown/idroid/";
                    if (target.startsWith(stopApple)) {
                        String system = target.substring(stopApple.length());
                        if (system.matches("iOS|iPadOS|macOS|watchOS|tvOS")) {
                            openRuntime(new Intent().setClassName(DashboardActivity.this, "dev.idroid.panel.AppleEntry")
                                    .putExtra("system", system).putExtra("shutdown", true));
                        }
                        return true;
                    }
                    String apple = LocalDashboard.ORIGIN + "/launch/idroid/";
                    if (target.startsWith(apple)) {
                        String system = target.substring(apple.length());
                        if (system.matches("iOS|iPadOS|macOS|watchOS|tvOS")) {
                            openRuntime(new Intent().setClassName(DashboardActivity.this, "dev.idroid.panel.AppleEntry")
                                    .putExtra("system", system));
                        }
                        return true;
                    }
                    if ("https".equals(uri.getScheme()) && "www.microsoft.com".equals(uri.getHost())
                            && uri.getPath() != null && uri.getPath().startsWith("/en-us/software-download/")) {
                        startActivity(new Intent(Intent.ACTION_VIEW, uri));
                        return true;
                    }
                }
                if (uri.toString().startsWith(LocalDashboard.ORIGIN + "/")) return false;
                if ("https".equals(uri.getScheme()) && "127.0.0.1".equals(uri.getHost())
                        && uri.getPort() >= 20000 && uri.getPort() <= 20999) {
                    if (!request.isForMainFrame()) return false;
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
                Uri endpoint = Uri.parse(error.getUrl());
                boolean service = "https".equals(endpoint.getScheme()) && "127.0.0.1".equals(endpoint.getHost())
                        && endpoint.getPort() >= 20000 && endpoint.getPort() <= 20999;
                if ((service || error.getUrl().startsWith(LocalDashboard.ORIGIN + "/"))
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

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        if(web!=null && web.getUrl()!=null && web.getUrl().startsWith(LocalDashboard.ORIGIN+"/")) navigateInventory();
    }

    private void navigateInventory() {
        String selection=getIntent().getStringExtra("selection");
        if(selection==null)return;
        getIntent().removeExtra("selection");
        web.evaluateJavascript("window.dveNavigate?.("+org.json.JSONObject.quote(selection)+")",null);
    }

    private void refreshGuests() {
        if (web == null || web.getUrl() == null || !web.getUrl().startsWith(LocalDashboard.ORIGIN + "/")) return;
        // File presence indicates a prepared system, not a running or healthy guest.
        String[][] guests = {
            {"Windows apps", "windows/rootfs/Windows/System32/ntdll.dll"},
            {"iOS", "apple/root/sbin/launchd"}, {"iPadOS", "apple/pad/root/sbin/launchd"},
            {"macOS", "apple/mac/root/sbin/launchd"}, {"tvOS", "apple/tv/root/sbin/launchd"},
            {"watchOS", "apple/watch/root/sbin/launchd"}
        };
        org.json.JSONArray prepared = new org.json.JSONArray();
        for (String[] guest : guests) {
            if (new java.io.File(getFilesDir(), guest[1]).isFile()) prepared.put(guest[0]);
        }
        web.evaluateJavascript("window.dvePrepared=" + prepared
                + ";window.dispatchEvent(new Event('dve-guests'))", null);
    }

    private String updateAddress() {
        String ip = NetworkUtils.getPreferredLanIp();
        String url = ip.equals("127.0.0.1") ? null : "https://" + ip + ":8443";
        TextView address = findViewById(R.id.dashboard_url);
        address.setText(url == null ? "Web UI · LAN unavailable" : "Web UI    " + url);
        findViewById(R.id.dashboard_copy).setEnabled(url != null);
        if (web!=null && web.getUrl()!=null && web.getUrl().startsWith(LocalDashboard.ORIGIN+"/")) {
            web.evaluateJavascript("typeof window.dveAddress==='function' && (window.dveAddress("+
                    org.json.JSONObject.quote(url==null?"":url)+"),true)", ready -> {
                if ("true".equals(ready)) ((android.view.View)address.getParent()).setVisibility(android.view.View.GONE);
            });
        }
        return url;
    }

    private final Runnable refreshAddress = new Runnable() {
        @Override public void run() {
            updateAddress();
            web.postDelayed(this, 5000);
        }
    };

    private void showOnExternalDisplay() {
        if (web == null || web.getUrl() == null || !web.getUrl().startsWith(LocalDashboard.ORIGIN + "/")) {
            Toast.makeText(this, "Open a guest console first", Toast.LENGTH_SHORT).show();
            return;
        }
        fullscreen.hide();
        web.evaluateJavascript("window.dveExternalView?.()||''", json -> {
            if (isFinishing() || isDestroyed()) return;
            try {
                String raw = json == null || "null".equals(json) ? "" : json;
                if (raw.startsWith("\"")) raw = new org.json.JSONArray("[" + raw + "]").getString(0);
                org.json.JSONObject view = raw.isEmpty() ? new org.json.JSONObject() : new org.json.JSONObject(raw);
                String type = view.optString("type");
                String guestId = view.optString("guestId");
                String name = view.optString("name");
                String tab = view.optString("guestTab", "console");
                if ("local".equals(type) && !ExternalDisplays.localLaunchPath(guestId, name).isEmpty()) {
                    ExternalDisplay.showLocalGuest(this, guestId, name);
                    return;
                }
                if (ExternalDisplays.webConsole(type, tab) || "guest".equals(type) || "local".equals(type)) {
                    org.json.JSONObject selection = new org.json.JSONObject()
                            .put("type", type).put("node", view.optString("nodeId"))
                            .put("id", guestId);
                    ExternalDisplay.showConsole(this, selection.toString(),
                            "desktop".equals(tab) ? "desktop" : "console");
                    return;
                }
                Toast.makeText(this, "Open a guest console or desktop first", Toast.LENGTH_SHORT).show();
            } catch (org.json.JSONException e) {
                Toast.makeText(this, "Open a guest console or desktop first", Toast.LENGTH_SHORT).show();
            }
        });
    }

    @Override protected void onResume() {
        super.onResume();
        if (web != null) { refreshAddress.run(); refreshGuests(); }
        if (external != null)
            external.setVisibility(ExternalDisplay.available(this) ? android.view.View.VISIBLE : android.view.View.GONE);
    }

    @Override public void onTrimMemory(int level) {
        super.onTrimMemory(level);
        // Hiding the UI alone is a normal app switch. Keep drafts in that case.
        if (level == android.content.ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN ||
                level < android.content.ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW) return;
        if (web != null && !isDestroyed() && web.getUrl()!=null &&
                web.getUrl().startsWith(LocalDashboard.ORIGIN+"/")) {
            web.evaluateJavascript("window.dveTrimWorkspaces?.()", null);
        }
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

    @Override public void onBackPressed() {
        if (!fullscreen.hide()) moveTaskToBack(true);
    }

    @Override protected void onDestroy() {
        fullscreen.hide();
        ExternalDisplay.unlisten(this, displays);
        ExternalDisplay.dismissPresentation();
        if (loader != null) loader.interrupt();
        if (web != null) web.destroy();
        super.onDestroy();
    }
}
