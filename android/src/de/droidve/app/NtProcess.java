package de.droidve.app;

import android.content.Context;
import android.os.SystemClock;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.util.concurrent.TimeUnit;

// Owns one trusted packaged worker. The caller serializes access on a background thread.
final class NtProcess implements AutoCloseable {
    private final Process child;
    private final InputStream replies;
    final int pid;

    NtProcess(Context context) throws IOException, InterruptedException {
        File binary = new File(context.getApplicationInfo().nativeLibraryDir,"libdvent_worker.so");
        ProcessBuilder builder = new ProcessBuilder(binary.getAbsolutePath())
            .directory(context.getCacheDir()).redirectError(ProcessBuilder.Redirect.INHERIT);
        builder.environment().clear();
        child = builder.start();
        replies = child.getInputStream();
        try {
            String greeting = readLine();
            if (!greeting.matches("READY [1-9][0-9]{0,8}")) throw new IOException("Worker did not start");
            pid = Integer.parseInt(greeting.substring(6));
        } catch (IOException | InterruptedException error) {
            close();
            throw error;
        }
    }

    private String readLine() throws IOException, InterruptedException {
        long deadline = SystemClock.elapsedRealtime()+5000;
        StringBuilder text = new StringBuilder();
        while (SystemClock.elapsedRealtime()<deadline && text.length()<64) {
            if (replies.available()==0 && child.isAlive()) {
                Thread.sleep(5);
                continue;
            }
            int ch = replies.read();
            if (ch<0) throw new IOException("Worker disconnected");
            if (ch=='\n') return text.toString();
            text.append((char)ch);
        }
        throw new IOException("Worker response timed out or exceeded size limit");
    }

    private void send(char command) throws IOException {
        child.getOutputStream().write(command);
        child.getOutputStream().flush();
    }

    private void expect(char command,String expected) throws IOException, InterruptedException {
        send(command);
        if (!expected.equals(readLine())) throw new IOException("Unexpected worker state");
    }

    private int finish(boolean terminate) throws IOException, InterruptedException {
        if (terminate) child.destroyForcibly();
        else send('Q');
        if (!child.waitFor(5,TimeUnit.SECONDS)) throw new IOException("Worker did not exit");
        return child.exitValue();
    }

    public void close() {
        if (child.isAlive()) child.destroyForcibly();
        try { child.waitFor(5,TimeUnit.SECONDS); }
        catch (InterruptedException interrupted) { Thread.currentThread().interrupt(); }
        try { replies.close(); } catch (IOException ignored) {}
        try { child.getOutputStream().close(); } catch (IOException ignored) {}
    }

    private static String checkFixture(Context context) throws IOException, InterruptedException {
        File fixture = new File(context.getApplicationInfo().nativeLibraryDir,"libdvent_contract.so");
        if (!fixture.exists()) return "";
        ProcessBuilder builder = new ProcessBuilder(fixture.getAbsolutePath())
                .directory(context.getCacheDir());
        builder.environment().clear();
        Process process = builder.start();
        try {
            if (!process.waitFor(5,TimeUnit.SECONDS)) throw new IOException("Fixture timeout");
            int code = process.exitValue();
            if (code != 73) throw new IOException("Fixture returned " + code);
            return "\nPASS   Linked Windows ARM64 test code returned " + code;
        } finally {
            if (process.isAlive()) {
                process.destroyForcibly();
                process.waitFor(5,TimeUnit.SECONDS);
            }
            process.getInputStream().close();
            process.getErrorStream().close();
            process.getOutputStream().close();
        }
    }

    static String check(Context context) {
        try (NtProcess a = new NtProcess(context); NtProcess b = new NtProcess(context)) {
            if (a.pid==b.pid || a.pid==android.os.Process.myPid() || b.pid==android.os.Process.myPid())
                throw new IOException("Unexpected process identity");
            a.expect('?',"0 0");
            b.expect('?',"0 0");
            a.expect('F',"FILE 74");
            a.expect('A',"65 0");
            a.expect('S',"65 1");
            b.expect('?',"0 0");
            b.expect('B',"66 0");
            a.expect('?',"65 1");
            if (a.child.waitFor(25,TimeUnit.MILLISECONDS)) throw new IOException("Premature exit");
            int code = a.finish(false);
            if (code!=65) throw new IOException("Wrong exit code");
            b.expect('?',"66 0");
            int killed = b.finish(true);
            if (killed==0 || b.child.isAlive()) throw new IOException("Termination failed");
            return "\nPASS   Synchronous NT file operations returned 74\nPASS   Separate processes " + a.pid + " and " + b.pid
                + "\nPASS   Private memory and event state"
                + "\nPASS   Timed wait, exit " + code + ", forced stop " + killed + checkFixture(context);
        } catch (IOException e) {
            return "\nFAIL   " + e.getMessage();
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return "\nFAIL   Process check interrupted";
        }
    }
}
