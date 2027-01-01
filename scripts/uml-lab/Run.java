package de.droidve.umllab;

import android.app.Instrumentation;
import android.content.Context;
import android.os.Bundle;
import java.io.File;
import java.util.concurrent.TimeUnit;

public final class Run extends Instrumentation {
    public void onCreate(Bundle args) {
        super.onCreate(args);
        start();
    }

    public void onStart() {
        Bundle result = new Bundle();
        int status = 1;
        try {
            Context c = getTargetContext();
            String lib = c.getApplicationInfo().nativeLibraryDir;
            File home = c.getFilesDir();
            ProcessBuilder pb = new ProcessBuilder(lib + "/libdveuml_test.so", "-test.v",
                    "-test.run", "^TestDroidXAndroid$", "-test.timeout", "180s")
                    .directory(home).redirectErrorStream(true).redirectOutput(new File(home,"boot.log"));
            pb.environment().put("DVE_UML_TEST_LIB", lib);
            pb.environment().put("DVE_UML_TEST_HOME", home.getAbsolutePath());
            pb.environment().put("TMPDIR", c.getCacheDir().getAbsolutePath());
            Process p = pb.start();
            if (p.waitFor(190, TimeUnit.SECONDS)) status = p.exitValue();
            else p.destroyForcibly();
        } catch (Exception ex) {
            result.putString("failure", ex.toString());
        }
        result.putInt("exit",status);
        finish(status, result);
    }
}
