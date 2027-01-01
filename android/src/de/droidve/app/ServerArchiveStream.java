package de.droidve.app;

import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.function.LongConsumer;

// The provider owns the archive. Keep settings out of command lines and never
// mix the worker's diagnostic stream into the encrypted bytes.
final class ServerArchiveStream {
    static final class SourceChanged extends IOException {}
    static final class InsufficientSpace extends IOException {}
    static final class IncompatibleSettings extends IOException {}
    private ServerArchiveStream() {}

    static void run(String binary, File home, String settings, long budget,
                    InputStream source, OutputStream destination, LongConsumer progress) throws Exception {
        transfer(binary,home,settings,budget,source,destination,progress,false);
    }

    static String restoreWithInventory(String binary, File home, String settings, long budget,
                                       InputStream source, LongConsumer progress) throws Exception {
        return transfer(binary,home,settings,budget,source,null,progress,true);
    }

    private static String transfer(String binary, File home, String settings, long budget,
                                   InputStream source, OutputStream destination, LongConsumer progress,
                                   boolean inventory) throws Exception {
        boolean exporting = destination != null;
        if (exporting == (source != null)) throw new IOException();
        if (!exporting && budget <= 0) throw new InsufficientSpace();
        byte[] line = settings.getBytes(StandardCharsets.UTF_8);
        if (line.length > 65536 || settings.indexOf('\n') >= 0) throw new IOException();
        ProcessBuilder builder = new ProcessBuilder(binary, exporting ? "server-backup" : "server-restore",
                "--home", home.getAbsolutePath(), "--archive", "-", "--budget", Long.toString(budget));
        if (inventory) builder.command().add("--inventory");
        String result = null;
        builder.redirectError(new File("/dev/null"));
        Process worker = builder.start();
        try {
            try (OutputStream stdin = worker.getOutputStream()) {
                stdin.write(line);
                stdin.write('\n');
                if (!exporting) copy(source, stdin, progress);
            }
            try (InputStream stdout = worker.getInputStream()) {
                if (exporting) {
                    if (copy(stdout, destination, progress) == 0) throw new IOException();
                    destination.flush();
                } else if (inventory) {
                    ByteArrayOutputStream data = new ByteArrayOutputStream();
                    byte[] buf = new byte[8192];
                    int n;
                    while ((n = stdout.read(buf)) != -1) {
                        if (data.size()+n > 65537) throw new IOException();
                        data.write(buf,0,n);
                    }
                    result = data.toString("UTF-8");
                } else if (stdout.read() != -1) throw new IOException();
            }
            int status = worker.waitFor();

            if (exporting && status == 75) throw new SourceChanged();
            if (status != 0) throw new IOException();
            return result;
        } catch (IOException failure) {
            // An early restore refusal can close stdin while the provider still has data.
            if (!exporting && worker.waitFor(2, java.util.concurrent.TimeUnit.SECONDS)) {
                if (worker.exitValue() == 73) throw new InsufficientSpace();
                if (worker.exitValue() == 74) throw new IncompatibleSettings();
            }
            throw failure;
        } finally {
            if (worker.isAlive()) {
                worker.destroyForcibly();
                worker.waitFor();
            }
        }
    }

    private static long copy(InputStream in, OutputStream out, LongConsumer progress) throws IOException {
        byte[] buffer = new byte[256 * 1024];
        int n;
        long total = 0, last = System.nanoTime();
        while ((n = in.read(buffer)) != -1) {
            out.write(buffer, 0, n);
            total += n;
            long now = System.nanoTime();
            if (now - last >= 500_000_000L) {
                progress.accept(total);
                last = now;
            }
        }
        progress.accept(total);
        return total;
    }
}
