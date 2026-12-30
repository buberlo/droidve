package de.droidve.app;

import java.io.BufferedWriter;
import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStreamWriter;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
import java.util.Date;
import java.util.Locale;

public final class LogBuffer {
    private static final int MAX_LINES = 250;
    private static final long MAX_LOG_FILE_BYTES = 512 * 1024;

    private final ArrayDeque<String> ring = new ArrayDeque<>(MAX_LINES);
    private final File logFile;

    public LogBuffer(File logFile) {
        this.logFile = logFile;
    }

    public synchronized void append(String line) {
        if (line == null) {
            return;
        }
        if (ring.size() >= MAX_LINES) {
            ring.removeFirst();
        }
        ring.addLast(line);
        writeToFile(line);
    }

    public void appendSystem(String msg) {
        String ts = new SimpleDateFormat("HH:mm:ss", Locale.US).format(new Date());
        append("[" + ts + "] [app] " + msg);
    }

    public synchronized String snapshot() {
        if (ring.isEmpty()) {
            return "";
        }
        StringBuilder sb = new StringBuilder(ring.size() * 64);
        for (String line : ring) {
            sb.append(line).append('\n');
        }
        return sb.toString();
    }

    public synchronized void clear() {
        ring.clear();
        if (logFile != null && logFile.exists()) {
            //noinspection ResultOfMethodCallIgnored
            logFile.delete();
        }
    }

    private void writeToFile(String line) {
        if (logFile == null) {
            return;
        }
        try {
            File parent = logFile.getParentFile();
            if (parent != null && !parent.exists()) {
                //noinspection ResultOfMethodCallIgnored
                parent.mkdirs();
            }
            boolean append = !logFile.exists() || logFile.length() < MAX_LOG_FILE_BYTES;
            try (BufferedWriter bw = new BufferedWriter(
                    new OutputStreamWriter(new FileOutputStream(logFile, append), StandardCharsets.UTF_8))) {
                bw.write(line);
                bw.newLine();
            }
        } catch (Exception ignored) {
        }
    }
}
