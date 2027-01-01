package de.droidve.app;

import android.app.Activity;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.WebChromeClient;

/** WebView requires both custom-view callbacks to expose the Fullscreen API. */
final class ConsoleFullscreen {
    private final Activity host;
    private View screen;
    private WebChromeClient.CustomViewCallback exit;
    private int savedFlags;

    ConsoleFullscreen(Activity host) {
        this.host = host;
    }

    void show(View view, WebChromeClient.CustomViewCallback callback) {
        if (screen != null || host.isFinishing()) {
            callback.onCustomViewHidden();
            return;
        }
        screen = view;
        exit = callback;
        View decor = host.getWindow().getDecorView();
        savedFlags = decor.getSystemUiVisibility();
        host.addContentView(view, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        decor.setSystemUiVisibility(savedFlags | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION);
        view.requestFocus();
    }

    boolean hide() {
        if (screen == null) return false;
        View view = screen;
        WebChromeClient.CustomViewCallback callback = exit;
        screen = null;
        exit = null;
        if (view.getParent() instanceof ViewGroup) ((ViewGroup) view.getParent()).removeView(view);
        host.getWindow().getDecorView().setSystemUiVisibility(savedFlags);
        callback.onCustomViewHidden();
        return true;
    }
}
