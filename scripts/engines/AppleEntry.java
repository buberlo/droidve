package dev.idroid.panel;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.os.Bundle;
import android.widget.Toast;

/** Private entry point in the Apple runtime process. */
public final class AppleEntry extends Activity {
    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        String system = getIntent().getStringExtra("system");
        for (Device device : Device.listed()) {
            if (device.system.equals(system)) {
                if (getIntent().getBooleanExtra("shutdown", false)) {
                    confirmStop(device);
                } else if (Device.current(this) == device) {
                    open(false);
                } else if (DownloadService.running()) {
                    Toast.makeText(this, "Finish the current firmware download first", Toast.LENGTH_LONG).show();
                    finish();
                } else if (!Kernel.inSession() && !Kernel.hasFirmware(this)) {
                    change(device);
                } else {
                    new AlertDialog.Builder(this).setTitle("Open " + system + "?")
                            .setMessage("Switching devices stops the current Apple guest. Save your work first.")
                            .setPositiveButton("Continue", (dialog, button) -> change(device))
                            .setNegativeButton("Cancel", (dialog, button) -> finish())
                            .setOnCancelListener(dialog -> finish()).show();
                }
                return;
            }
        }
        finish();
    }

    private void confirmStop(Device device) {
        if (Device.current(this) != device || !Kernel.inSession() || DownloadService.running()) {
            Toast.makeText(this, "Guest state changed. Check the inventory and try again.", Toast.LENGTH_LONG).show();
            finish();
            return;
        }
        new AlertDialog.Builder(this).setTitle("Shut down " + device.system + "?")
                .setMessage("Save your work first. This ends the console and stops all running Apple guests, including any paired watch. Installed apps and data stay on the tablet.")
                .setPositiveButton("Shut down", (dialog, button) -> shutdown(this, device))
                .setNegativeButton("Cancel", (dialog, button) -> finish())
                .setOnCancelListener(dialog -> finish()).show();
    }

    private static boolean stopping;
    static void shutdown(Activity owner, Device expected) {
        if (stopping) return;
        if (DownloadService.running() || (expected != null &&
                (Device.current(owner) != expected || !Kernel.inSession()))) {
            Toast.makeText(owner, "Guest state changed. Check the inventory and try again.", Toast.LENGTH_LONG).show();
            owner.finish();
            return;
        }
        stopping = true;
        String id = Device.current(owner).system.toLowerCase(java.util.Locale.ROOT);
        LocationLink.stop(owner);
        new Thread(() -> {
            Kernel.shutdownAll(owner);
            owner.runOnUiThread(() -> de.droidve.app.ModuleStatus.stopped(owner, id, () -> {
                MainActivity.closeTask();
                if (!owner.isFinishing() && !owner.isDestroyed()) owner.finish();
                // Only the private :apple process is retired after reporting the stop.
                new android.os.Handler(android.os.Looper.getMainLooper()).postDelayed(
                        () -> android.os.Process.killProcess(android.os.Process.myPid()), 300);
            }));
        }, "shutdown-all").start();
    }

    private void change(Device device) {
        new Thread(() -> {
            Kernel.switchTo(getApplicationContext(), device);
            runOnUiThread(() -> {
                if (Device.current(this) == device) open(true);
                else finish();
            });
        }, "DroidVE-device").start();
    }

    private void open(boolean switched) {
        startActivity(new Intent(this, MainActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_NO_ANIMATION | (switched ? 0 : Intent.FLAG_ACTIVITY_REORDER_TO_FRONT)));
        finish();
    }
}
