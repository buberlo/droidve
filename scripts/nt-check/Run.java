package de.droidve.ntcheck;

import android.app.Instrumentation;
import android.os.Bundle;
import android.os.Process;
import de.droidve.app.NtExecutive;

public class Run extends Instrumentation {
    public void onCreate(Bundle args) {
        super.onCreate(args);
        start();
    }
    public void onStart() {
        Bundle report = new Bundle();
        if (!Process.is64Bit()) {
            finish(1,report);
            return;
        }
        String result = NtExecutive.check(getTargetContext());
        report.putString("stream","\nDroidVE NT executive / " + System.getProperty("os.arch") + "\n" + result + "\nNT_CHECK_COMPLETE\n");
        finish(result.startsWith("PASS") && !result.contains("FAIL") ? 0 : 1,report);
    }
}
