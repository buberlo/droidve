package de.droidve.app;

import android.app.Activity;
import android.app.AlertDialog;
import java.util.concurrent.atomic.AtomicBoolean;

public final class NtExecutive {
    private static final AtomicBoolean busy = new AtomicBoolean();
    private NtExecutive() {}
    private static native String runChecks();

    public static String check(android.content.Context context) {
        if (!busy.compareAndSet(false,true)) return "Check already in progress";
        try {
            System.loadLibrary("dvent");
            String result = runChecks();
            return result.startsWith("PASS") ? result + NtProcess.check(context) : result;
        } catch (LinkageError failure) {
            return "ARM64 module unavailable";
        } finally {
            busy.set(false);
        }
    }

    static void show(Activity host) {
        new Thread(() -> {
            String result = check(host);
            host.runOnUiThread(() -> {
                if (host.isFinishing() || host.isDestroyed()) return;
                new AlertDialog.Builder(host).setTitle("NT executive · ARM64")
                    .setMessage(result + "\n\nExperimental user-mode primitives. This test does not boot Windows or require KVM.")
                    .setPositiveButton("Close",null).show();
            });
        }, "DroidVE-NT").start();
    }
}
