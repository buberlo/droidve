package de.droidve.app;

import android.app.Activity;
import android.app.ActivityOptions;
import android.app.Presentation;
import android.content.Context;
import android.content.Intent;
import android.hardware.display.DisplayManager;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.view.Display;
import android.widget.Toast;
import java.util.ArrayList;

/** DisplayManager glue for the experimental external-display prototype. */
final class ExternalDisplay {
    interface Watcher { void changed(boolean available); }

    private static final Handler UI = new Handler(Looper.getMainLooper());
    private static volatile ExternalDisplays.Session session = ExternalDisplays.Session.IDLE;
    private static volatile int showingId = -1;
    private static volatile String showingKind = "";
    private static Presentation presentation;

    private ExternalDisplay() {}

    static ExternalDisplays.Candidate[] candidates(Context context) {
        DisplayManager manager = context.getSystemService(DisplayManager.class);
        if (manager == null) return new ExternalDisplays.Candidate[0];
        Display[] all = manager.getDisplays();
        Display[] presented = manager.getDisplays(DisplayManager.DISPLAY_CATEGORY_PRESENTATION);
        ArrayList<ExternalDisplays.Candidate> list = new ArrayList<>();
        add(list, all);
        add(list, presented);
        return list.toArray(new ExternalDisplays.Candidate[0]);
    }

    private static void add(ArrayList<ExternalDisplays.Candidate> list, Display[] displays) {
        if (displays == null) return;
        for (Display display : displays) {
            if (display == null) continue;
            boolean known = false;
            for (ExternalDisplays.Candidate existing : list) {
                if (existing.id == display.getDisplayId()) { known = true; break; }
            }
            if (known) continue;
            list.add(new ExternalDisplays.Candidate(
                    display.getDisplayId(),
                    display.isValid(),
                    (display.getFlags() & Display.FLAG_PRESENTATION) != 0,
                    display.getState(),
                    display.getName()));
        }
    }

    static ExternalDisplays.Candidate secondary(Context context) {
        return ExternalDisplays.pick(candidates(context));
    }

    static boolean available(Context context) {
        return secondary(context) != null;
    }

    static int currentId(Activity host) {
        if (Build.VERSION.SDK_INT >= 30) {
            Display display = host.getDisplay();
            if (display != null) return display.getDisplayId();
        }
        return host.getWindowManager().getDefaultDisplay().getDisplayId();
    }

    static boolean onSecondary(Activity host) {
        return currentId(host) != Display.DEFAULT_DISPLAY;
    }

    static Display display(Context context, int id) {
        DisplayManager manager = context.getSystemService(DisplayManager.class);
        return manager == null ? null : manager.getDisplay(id);
    }

    static DisplayManager.DisplayListener listen(Context context, Watcher watcher) {
        DisplayManager manager = context.getSystemService(DisplayManager.class);
        if (manager == null) return null;
        DisplayManager.DisplayListener listener = new DisplayManager.DisplayListener() {
            public void onDisplayAdded(int displayId) { announce(watcher, context); }
            public void onDisplayRemoved(int displayId) {
                session = ExternalDisplays.afterDisconnect(session, showingId, displayId);
                if (session == ExternalDisplays.Session.FALLBACK) {
                    dismissPresentation();
                    showingId = -1;
                    showingKind = "";
                    session = ExternalDisplays.Session.IDLE;
                }
                announce(watcher, context);
            }
            public void onDisplayChanged(int displayId) { announce(watcher, context); }
        };
        manager.registerDisplayListener(listener, UI);
        announce(watcher, context);
        return listener;
    }

    static void unlisten(Context context, DisplayManager.DisplayListener listener) {
        if (listener == null) return;
        DisplayManager manager = context.getSystemService(DisplayManager.class);
        if (manager != null) manager.unregisterDisplayListener(listener);
    }

    private static void announce(Watcher watcher, Context context) {
        if (watcher != null) watcher.changed(available(context));
    }

    static boolean launch(Activity host, Intent intent, int displayId) {
        if (host == null || intent == null || displayId == Display.DEFAULT_DISPLAY) return false;
        if (Build.VERSION.SDK_INT < 26) return false;
        try {
            ActivityOptions options = ActivityOptions.makeBasic();
            options.setLaunchDisplayId(displayId);
            host.startActivity(intent, options.toBundle());
            mark(displayId, "activity");
            return true;
        } catch (RuntimeException failed) {
            return false;
        }
    }

    static void launchOnDefault(Activity host, Intent intent) {
        if (Build.VERSION.SDK_INT >= 26) {
            ActivityOptions options = ActivityOptions.makeBasic();
            options.setLaunchDisplayId(Display.DEFAULT_DISPLAY);
            host.startActivity(intent, options.toBundle());
        } else {
            host.startActivity(intent);
        }
    }

    static boolean showGuestActivity(Activity host) {
        ExternalDisplays.Candidate target = secondary(host);
        if (target == null) {
            Toast.makeText(host, "No external display connected", Toast.LENGTH_SHORT).show();
            return false;
        }
        Intent guest = new Intent(host, host.getClass());
        Intent current = host.getIntent();
        if (current != null) {
            if (current.getExtras() != null) guest.putExtras(current);
            if (current.getData() != null) guest.setDataAndType(current.getData(), current.getType());
            if (current.getAction() != null) guest.setAction(current.getAction());
        }
        guest.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
                | Intent.FLAG_ACTIVITY_NO_ANIMATION);
        ExternalDisplays.Route route = ExternalDisplays.route(target, true);
        if (route == ExternalDisplays.Route.ACTIVITY && launch(host, guest, target.id)) {
            pinDashboard(host);
            Toast.makeText(host, "Guest moved to the external display", Toast.LENGTH_SHORT).show();
            return true;
        }
        return presentFallback(host, target.id, null, null);
    }

    static boolean showConsole(Activity host, String selection, String guestTab) {
        ExternalDisplays.Candidate target = secondary(host);
        if (target == null) {
            Toast.makeText(host, "No external display connected", Toast.LENGTH_SHORT).show();
            return false;
        }
        Intent intent = new Intent(host, ExternalConsoleActivity.class)
                .putExtra("selection", selection == null ? "" : selection)
                .putExtra("guestTab", guestTab == null ? "console" : guestTab)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_MULTIPLE_TASK
                        | Intent.FLAG_ACTIVITY_NO_ANIMATION);
        if (launch(host, intent, target.id)) {
            Toast.makeText(host, "Guest console opened on the external display", Toast.LENGTH_SHORT).show();
            return true;
        }
        return presentFallback(host, target.id, selection, guestTab);
    }

    static boolean showLocalGuest(Activity host, String guestId, String guestName) {
        String path = ExternalDisplays.localLaunchPath(guestId, guestName);
        if (path.isEmpty()) return false;
        ExternalDisplays.Candidate target = secondary(host);
        if (target == null) {
            Toast.makeText(host, "No external display connected", Toast.LENGTH_SHORT).show();
            return false;
        }
        Intent intent;
        if ("pocketnt".equals(path)) {
            intent = new Intent(Intent.ACTION_MAIN).setClassName(host, "com.pocketnt.app.MainActivity");
        } else {
            intent = new Intent().setClassName(host, "dev.idroid.panel.AppleEntry")
                    .putExtra("system", guestName);
        }
        intent.addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_NO_ANIMATION);
        if (launch(host, intent, target.id)) {
            Toast.makeText(host, "Guest moved to the external display", Toast.LENGTH_SHORT).show();
            return true;
        }
        Toast.makeText(host, "This display cannot host the guest window", Toast.LENGTH_LONG).show();
        return false;
    }

    static void returnToTablet(Activity host) {
        dismissPresentation();
        Intent guest = new Intent(host, host.getClass());
        Intent current = host.getIntent();
        if (current != null && current.getExtras() != null) guest.putExtras(current);
        guest.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT
                | Intent.FLAG_ACTIVITY_NO_ANIMATION);
        launchOnDefault(host, guest);
        session = ExternalDisplays.Session.IDLE;
        showingId = -1;
        showingKind = "";
    }

    static void pinDashboard(Activity host) {
        Intent dash = new Intent(host, DashboardActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_NO_ANIMATION);
        launchOnDefault(host, dash);
    }

    static boolean presentFallback(Activity host, int displayId, String selection, String guestTab) {
        Display target = display(host, displayId);
        if (target == null || !target.isValid()) return false;
        dismissPresentation();
        try {
            GuestPresentation shown = new GuestPresentation(host, target, selection, guestTab);
            shown.setOnDismissListener(dialog -> {
                if (presentation == shown) {
                    presentation = null;
                    if (session == ExternalDisplays.Session.SHOWING) {
                        session = ExternalDisplays.Session.IDLE;
                        showingId = -1;
                    }
                }
            });
            shown.show();
            presentation = shown;
            mark(displayId, "presentation");
            Toast.makeText(host, "Guest presented on the external display", Toast.LENGTH_SHORT).show();
            return true;
        } catch (RuntimeException failed) {
            Toast.makeText(host, "External display rejected the guest window", Toast.LENGTH_LONG).show();
            return false;
        }
    }

    static void dismissPresentation() {
        Presentation current = presentation;
        presentation = null;
        if (current != null) {
            try { current.dismiss(); } catch (RuntimeException ignored) {}
        }
    }

    static boolean showing() {
        return session == ExternalDisplays.Session.SHOWING;
    }

    static String showingKind() { return showingKind; }

    private static void mark(int displayId, String kind) {
        session = ExternalDisplays.Session.SHOWING;
        showingId = displayId;
        showingKind = kind;
    }
}
