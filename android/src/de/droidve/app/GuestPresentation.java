package de.droidve.app;

import android.app.Activity;
import android.app.Presentation;
import android.graphics.Color;
import android.os.Bundle;
import android.view.Display;
import android.view.Gravity;
import android.view.ViewGroup;
import android.view.WindowManager;
import android.webkit.WebView;
import android.widget.FrameLayout;
import android.widget.TextView;

/**
 * Fallback window for a secondary display that cannot host the guest activity.
 * Uses the presentation context so the guest is laid out at that display's
 * resolution and density.
 */
final class GuestPresentation extends Presentation {
    private final Activity host;
    private final String selection;
    private final String guestTab;
    private WebView web;

    GuestPresentation(Activity host, Display display, String selection, String guestTab) {
        super(host, display);
        this.host = host;
        this.selection = selection;
        this.guestTab = guestTab;
    }

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        if (getWindow() != null) {
            getWindow().clearFlags(WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE
                    | WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL);
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
        FrameLayout root = new FrameLayout(getContext());
        root.setBackgroundColor(0xff101820);
        if (selection != null) {
            web = new WebView(getContext());
            DashboardActivity.configureWebView(web);
            ExternalConsoleActivity.bind(host, web, selection, guestTab);
            root.addView(web, new FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        } else {
            TextView message = new TextView(getContext());
            message.setText("This display cannot host the guest activity.\nOpen the guest on the tablet, or use a display that allows app windows.");
            message.setTextColor(Color.WHITE);
            message.setTextSize(18);
            message.setGravity(Gravity.CENTER);
            message.setPadding(48, 48, 48, 48);
            root.addView(message, new FrameLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        }
        setContentView(root);
        setCancelable(false);
    }

    @Override protected void onStop() {
        if (web != null) {
            web.destroy();
            web = null;
        }
        super.onStop();
    }
}
