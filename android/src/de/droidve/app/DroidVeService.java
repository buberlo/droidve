package de.droidve.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

import javax.net.ssl.HttpsURLConnection;

public class DroidVeService extends Service {
    public static final String ACTION_START = "de.droidve.app.action.START";
    public static final String ACTION_STOP = "de.droidve.app.action.STOP";
    public static final String ACTION_RECONNECT = "de.droidve.app.action.RECONNECT";
    public static final String ACTION_RESET = "de.droidve.app.action.RESET";

    private static final String CHANNEL_ID = "droidve_node";
    private static final int NOTIF_ID = 4844;

    private static volatile boolean serviceRunning = false;
    private static volatile String lastExitMessage = "";
    private static volatile LogBuffer sharedLogs;

    private final ExecutorService lifecycleExec = Executors.newSingleThreadExecutor();
    private final ScheduledExecutorService notifExec = Executors.newSingleThreadScheduledExecutor();

    private PowerManager.WakeLock wakeLock;
    private volatile Process controllerProc;
    private volatile Process agentProc;
    private volatile boolean stopping = false;

    public static boolean isRunning() {
        return serviceRunning;
    }

    public static String getLastExitMessage() {
        return lastExitMessage;
    }

    public static String getLogSnapshot(Context ctx) {
        LogBuffer buf = ensureLogBuffer(ctx);
        return buf.snapshot();
    }

    private static synchronized LogBuffer ensureLogBuffer(Context ctx) {
        if (sharedLogs == null) {
            sharedLogs = new LogBuffer(new File(ctx.getApplicationContext().getFilesDir(), "agent.log"));
        }
        return sharedLogs;
    }

    @Override
    public void onCreate() {
        super.onCreate();
        ensureLogBuffer(this);
        createNotificationChannel();
        PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
        if (pm != null) {
            wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "DroidVE:NodeWakeLock");
            wakeLock.setReferenceCounted(false);
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (ServerRecovery.busy.get() || ServerRecovery.pending(this).exists()) { stopSelf(startId); return START_NOT_STICKY; }
        String action = (intent != null && intent.getAction() != null) ? intent.getAction() : ACTION_START;

        if (ACTION_STOP.equals(action)) {
            stopping = true;
            lifecycleExec.execute(new Runnable() {
                @Override
                public void run() {
                    stopAllInternal(true);
                    stopSelf();
                }
            });
            return START_NOT_STICKY;
        }

        if (ACTION_RESET.equals(action)) {
            stopping = true;
            lifecycleExec.execute(new Runnable() {
                @Override
                public void run() {
                    stopAllInternal(true);
                    File agentState = new File(new File(getFilesDir(), "agent"), "agent_state.json");
                    if (agentState.exists()) {
                        //noinspection ResultOfMethodCallIgnored
                        agentState.delete();
                    }
                    Prefs.clearClusterMembership(DroidVeService.this);
                    ensureLogBuffer(DroidVeService.this).appendSystem("Cluster membership cleared.");
                    stopSelf();
                }
            });
            return START_NOT_STICKY;
        }

        beginForeground(buildNotification("Starting DroidVE node...", 0));
        acquireWakeLock();
        serviceRunning = true;
        stopping = false;
        lastExitMessage = "";

        if (ACTION_RECONNECT.equals(action)) {
            lifecycleExec.execute(new Runnable() {
                @Override
                public void run() {
                    ensureLogBuffer(DroidVeService.this).appendSystem("Reconnecting node agent...");
                    stopProcessesOnly(false);
                    stopping = false;
                    startNodeStack();
                }
            });
        } else {
            lifecycleExec.execute(new Runnable() {
                @Override
                public void run() {
                    if (isProcessAlive(agentProc)) {
                        ensureLogBuffer(DroidVeService.this).appendSystem("Agent already running.");
                        return;
                    }
                    startNodeStack();
                }
            });
        }

        scheduleNotificationUpdates();
        return START_STICKY;
    }

    static JSONObject mountedDrives(Context context) throws Exception {
        JSONObject storage=new JSONObject();
            for (File mount : context.getExternalFilesDirs("droidve-disks")) {
                if (mount == null || !android.os.Environment.isExternalStorageRemovable(mount)
                        || !android.os.Environment.MEDIA_MOUNTED.equals(android.os.Environment.getExternalStorageState(mount))) continue;
                android.os.storage.StorageVolume volume = context.getSystemService(android.os.storage.StorageManager.class).getStorageVolume(mount);
                if (volume != null && volume.getUuid() != null)
                    storage.put("USB-" + volume.getUuid(), mount.getAbsolutePath());
            }
        return storage;
    }

    private File storageFile() {
        return new File(getFilesDir(), "removable-volumes.json");
    }

    // Re-evaluate the mounted drives without restarting the controller or guests.
    private String previousStorage;
    private synchronized void refreshStorage() {
        org.json.JSONObject storage = new org.json.JSONObject();
        File target = storageFile();
        try {
            storage = mountedDrives(this);
            String json = storage.toString();
            if (json.equals(previousStorage) && target.isFile()) return;
            File tmp = new File(target.getPath()+".tmp");
            java.nio.file.Files.write(tmp.toPath(), json.getBytes(StandardCharsets.UTF_8));
            android.system.Os.rename(tmp.getPath(), target.getPath());
            previousStorage = json;
        } catch (Exception e) {
            previousStorage = null;
            target.delete();
            ensureLogBuffer(this).appendSystem("Removable storage unavailable");
        }
    }

    private boolean notificationsScheduled;
    private void scheduleNotificationUpdates() {
        if (notificationsScheduled) return;
        notificationsScheduled = true;
        notifExec.scheduleWithFixedDelay(new Runnable() {
            @Override
            public void run() {
                if (!serviceRunning || stopping) {
                    return;
                }
                if (isProcessAlive(controllerProc)) refreshStorage();
                StatusClient.NodeStatus st = StatusClient.fetch();
                int runningGuests = st.runningGuestCount();
                String state;
                if (st.reachable && st.connected) {
                    state = "Connected";
                } else if (st.reachable && !st.approved && st.lastError.toLowerCase().contains("approval")) {
                    state = "Awaiting approval";
                } else if (isProcessAlive(agentProc)) {
                    state = "Connecting / Reconnecting";
                } else {
                    state = "Stopped";
                }
                String text = state + " · " + runningGuests + (runningGuests == 1 ? " guest running" : " guests running");
                NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
                if (nm != null) {
                    nm.notify(NOTIF_ID, buildNotification(text, runningGuests));
                }
            }
        }, 3, 5, TimeUnit.SECONDS);
    }

    private void startNodeStack() {
        LogBuffer logs = ensureLogBuffer(this);
        String nativeLibDir = getApplicationInfo().nativeLibraryDir;
        File coreBin = new File(nativeLibDir, "libdroidve_core.so");
        File runtimeBin = new File(nativeLibDir, "libdroidve_runtime.so");
        File extractBin = new File(nativeLibDir, "libdroidve_extract.so");

        if (!coreBin.exists()) {
            lastExitMessage = "Missing binary: " + coreBin.getAbsolutePath();
            logs.appendSystem("ERROR: " + lastExitMessage);
            return;
        }

        File agentDir = new File(getFilesDir(), "agent");
        File controllerDir = new File(getFilesDir(), "controller");
        //noinspection ResultOfMethodCallIgnored
        agentDir.mkdirs();

        boolean localController = Prefs.isLocalControllerMode(this);
        String nodeName = Prefs.getNodeName(this);
        String controllerUrl = Prefs.getControllerUrl(this);
        String pairingCode = Prefs.getPairingCode(this);
        String pairingToken = Prefs.getPairingToken(this);
        String caFingerprint = Prefs.getCaFingerprint(this);

        if (localController) {
            File appliancesDir = new File(controllerDir, "appliances");
            //noinspection ResultOfMethodCallIgnored
            controllerDir.mkdirs();
            //noinspection ResultOfMethodCallIgnored
            appliancesDir.mkdirs();
            try {
                if (ServiceBase.seed(this, appliancesDir)) logs.appendSystem("Debian base ready for offline installation.");
            } catch (java.io.IOException e) {
                logs.appendSystem("Debian base unavailable. Check storage and the app package.");
            }
            String adminPass = Prefs.getOrCreateLocalAdminPassword(this);
            if (!isProcessAlive(controllerProc)) {
                List<String> ctrlCmd = new ArrayList<>();
                ctrlCmd.add(coreBin.getAbsolutePath());
                ctrlCmd.add("controller");
                ctrlCmd.add("--listen");
                ctrlCmd.add(":8443");
                ctrlCmd.add("--data-dir");
                ctrlCmd.add(controllerDir.getAbsolutePath());
                ctrlCmd.add("--appliance-dir");
                ctrlCmd.add(appliancesDir.getAbsolutePath());
                ctrlCmd.add("--proxy-tls");

                logs.appendSystem("Starting local controller on :8443...");
                controllerProc = spawnProcess(ctrlCmd, "controller", logs);
                if (controllerProc == null) {
                    lastExitMessage = "Failed to start local controller";
                    return;
                }
            }

            controllerUrl = "https://127.0.0.1:8443";
            if (!waitForLocalControllerHealth(8000)) {
                lastExitMessage = "Local controller did not become ready";
                logs.appendSystem(lastExitMessage);
                return;
            }

            File agentState = new File(agentDir, "agent_state.json");
            if (!agentState.exists()) {
                LocalPairingTicket ticket = createLocalPairingTicket(adminPass, logs);
                if (ticket == null || ticket.fingerprint.isEmpty()) {
                    lastExitMessage = "Local pairing failed";
                    return;
                } else {
                    pairingCode = ticket.code;
                    pairingToken = ticket.token;
                    caFingerprint = ticket.fingerprint;
                    Prefs.setCaFingerprint(this, caFingerprint);
                }
            }
        }

        List<String> agentCmd = new ArrayList<>();
        agentCmd.add(coreBin.getAbsolutePath());
        agentCmd.add("agent");
        agentCmd.add("--runtime-bin");
        agentCmd.add(runtimeBin.getAbsolutePath());
        agentCmd.add("--extract-bin");
        agentCmd.add(extractBin.getAbsolutePath());
        agentCmd.add("--data-dir");
        agentCmd.add(agentDir.getAbsolutePath());
        agentCmd.add("--status-addr");
        agentCmd.add("127.0.0.1:48444");
        agentCmd.add("--node-name");
        agentCmd.add(nodeName);

        if (!controllerUrl.isEmpty()) {
            agentCmd.add("--controller");
            agentCmd.add(controllerUrl);
        }
        if (!pairingCode.isEmpty()) {
            agentCmd.add("--pairing-code");
            agentCmd.add(pairingCode);
        }
        if (!pairingToken.isEmpty()) {
            agentCmd.add("--pairing-token");
            agentCmd.add(pairingToken);
        }
        if (localController && caFingerprint.isEmpty()) {
            lastExitMessage = "Missing local CA fingerprint";
            return;
        }
        if (!caFingerprint.isEmpty()) {
            agentCmd.add("--ca-fingerprint");
            agentCmd.add(caFingerprint);
        } else {
            agentCmd.add("--insecure-tls");
        }

        logs.appendSystem("Starting agent (" + nodeName + ") -> "
                + (controllerUrl.isEmpty() ? "auto-discover" : controllerUrl));
        Process proc = spawnProcess(agentCmd, "agent", logs);
        agentProc = proc;
        if (proc == null) {
            lastExitMessage = "Failed to launch libdroidve_core.so";
            return;
        }

        final Process watched = proc;
        Thread watcher = new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    int code = watched.waitFor();
                    if (!stopping && watched == agentProc) {
                        lastExitMessage = "Agent exited with code " + code;
                        logs.appendSystem(lastExitMessage);
                    }
                } catch (InterruptedException ignored) {
                }
            }
        }, "droidve-agent-wait");
        watcher.setDaemon(true);
        watcher.start();
    }

    private Process spawnProcess(List<String> cmd, final String tag, final LogBuffer logs) {
        try {
            File filesDir = getFilesDir();
            File tmpDir = new File(filesDir, "tmp");
            File homeDir = new File(filesDir, "home");
            File cacheDir = new File(filesDir, "cache");
            //noinspection ResultOfMethodCallIgnored
            tmpDir.mkdirs();
            //noinspection ResultOfMethodCallIgnored
            homeDir.mkdirs();
            //noinspection ResultOfMethodCallIgnored
            cacheDir.mkdirs();

            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            Map<String, String> env = pb.environment();
            if ("controller".equals(tag)) {
                File qemu = new File(filesDir, "qemu");
                for (String name : getAssets().list("qemu")) {
                    File dest = new File(qemu, name.equals("en-us") ? "keymaps/en-us" : name);
                    dest.getParentFile().mkdirs();
                    File tmp = new File(qemu, ".part");
                    try (java.io.InputStream in = getAssets().open("qemu/" + name);
                         java.io.FileOutputStream out = new java.io.FileOutputStream(tmp)) {
                        byte[] buf = new byte[65536];
                        int n;
                        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                    }
                    android.system.Os.rename(tmp.getPath(), dest.getPath());
                }
                refreshStorage();
                env.put("DROIDVE_MODULES", getFilesDir().getAbsolutePath());
                env.put("DROIDVE_STORAGE_FILE", storageFile().getAbsolutePath());
                env.put("DROIDVE_QEMU", qemu.getAbsolutePath());
                env.put("DROIDVE_BIN", getApplicationInfo().nativeLibraryDir);
                env.put("DROIDVE_ADMIN_PASSWORD", Prefs.getOrCreateLocalAdminPassword(this));
            }
            env.put("TMPDIR", tmpDir.getAbsolutePath());
            env.put("HOME", homeDir.getAbsolutePath());
            env.put("XDG_CACHE_HOME", cacheDir.getAbsolutePath());
            final Process p = pb.start();
            Thread reader = new Thread(new Runnable() {
                @Override
                public void run() {
                    try (BufferedReader br = new BufferedReader(
                            new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8))) {
                        String line;
                        while ((line = br.readLine()) != null) {
                            logs.append("[" + tag + "] " + line);
                        }
                    } catch (Exception ignored) {
                    }
                }
            }, "droidve-log-" + tag);
            reader.setDaemon(true);
            reader.start();
            return p;
        } catch (Exception e) {
            logs.appendSystem("Failed to start " + tag + ": " + e.getMessage());
            return null;
        }
    }

    private void stopAllInternal(boolean emergencyStopGuests) {
        LogBuffer logs = ensureLogBuffer(this);
        logs.appendSystem(emergencyStopGuests ? "Emergency stop requested..." : "Stopping DroidVE service...");
        stopProcessesOnly(emergencyStopGuests);
        serviceRunning = false;
        releaseWakeLock();
        stopForeground(STOP_FOREGROUND_REMOVE);
    }

    private void stopProcessesOnly(boolean emergencyStopGuests) {
        if (emergencyStopGuests && isProcessAlive(agentProc)) {
            StatusClient.postEmergencyStop();
        }
        terminateProcess(agentProc);
        agentProc = null;
        terminateProcess(controllerProc);
        controllerProc = null;
    }

    private void terminateProcess(Process p) {
        if (p == null) {
            return;
        }
        try {
            p.destroy();
            if (!p.waitFor(2, TimeUnit.SECONDS)) {
                p.destroyForcibly();
                p.waitFor(1, TimeUnit.SECONDS);
            }
        } catch (Exception ignored) {
            try {
                p.destroyForcibly();
            } catch (Exception ignored2) {
            }
        }
    }

    private boolean isProcessAlive(Process p) {
        return p != null && p.isAlive();
    }

    private void beginForeground(Notification notif) {
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        } else {
            startForeground(NOTIF_ID, notif);
        }
    }

    private void acquireWakeLock() {
        if (wakeLock != null && !wakeLock.isHeld()) {
            try {
                wakeLock.acquire();
            } catch (Exception ignored) {
            }
        }
    }

    private void releaseWakeLock() {
        if (wakeLock != null && wakeLock.isHeld()) {
            try {
                wakeLock.release();
            } catch (Exception ignored) {
            }
        }
    }

    private void createNotificationChannel() {
        NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null) {
            return;
        }
        NotificationChannel ch = new NotificationChannel(
                CHANNEL_ID,
                getString(R.string.notif_channel_name),
                NotificationManager.IMPORTANCE_LOW
        );
        ch.setDescription(getString(R.string.notif_channel_desc));
        ch.setShowBadge(false);
        nm.createNotificationChannel(ch);
    }

    private Notification buildNotification(String statusText, int runningGuests) {
        Intent openIntent = new Intent(this, MainActivity.class);
        openIntent.setFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        PendingIntent openPi = PendingIntent.getActivity(
                this, 0, openIntent, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

        Intent stopIntent = new Intent(this, DroidVeService.class);
        stopIntent.setAction(ACTION_STOP);
        PendingIntent stopPi = PendingIntent.getService(
                this, 1, stopIntent, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);

        String roleTitle = Prefs.isLocalControllerMode(this)
                ? "DroidVE Controller + Worker"
                : "DroidVE Worker (" + Prefs.getNodeName(this) + ")";

        Notification.Action stopAction = new Notification.Action.Builder(
                null, "Stop", stopPi).build();

        return new Notification.Builder(this, CHANNEL_ID)
                .setContentTitle(roleTitle)
                .setContentText(statusText)
                .setSmallIcon(R.drawable.ic_notification)
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setContentIntent(openPi)
                .addAction(stopAction)
                .build();
    }

    @Override
    public void onDestroy() {
        stopping = true;
        notifExec.shutdownNow();
        stopProcessesOnly(true);
        serviceRunning = false;
        releaseWakeLock();
        lifecycleExec.shutdownNow();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    // --- Loopback HTTPS helpers for local Controller + Worker auto-pairing ---

    private static final class LocalPairingTicket {
        final String code;
        final String token;
        final String fingerprint;

        LocalPairingTicket(String code, String token, String fingerprint) {
            this.code = code;
            this.token = token;
            this.fingerprint = fingerprint;
        }
    }

    private HttpsURLConnection openLoopbackHttps(String path) throws Exception {
        return LocalDashboard.connect(this, path);
    }

    private boolean waitForLocalControllerHealth(long timeoutMs) {
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (System.currentTimeMillis() < deadline && !stopping) {
            HttpsURLConnection conn = null;
            try {
                conn = openLoopbackHttps("/api/v1/health");
                conn.setRequestMethod("GET");
                if (conn.getResponseCode() == 200) {
                    return true;
                }
            } catch (Exception ignored) {
            } finally {
                if (conn != null) {
                    conn.disconnect();
                }
            }
            try {
                Thread.sleep(300);
            } catch (InterruptedException e) {
                return false;
            }
        }
        return false;
    }

    private LocalPairingTicket createLocalPairingTicket(String adminPassword, LogBuffer logs) {
        HttpsURLConnection pairConn = null;
        try {
            String sessionToken = LocalDashboard.login(this, adminPassword);
            if (sessionToken.isEmpty()) {
                return null;
            }

            pairConn = openLoopbackHttps("/api/v1/cluster/pairing");
            pairConn.setRequestMethod("POST");
            pairConn.setRequestProperty("Content-Type", "application/json");
            pairConn.setRequestProperty("Cookie", "droidve_session=" + sessionToken);
            pairConn.setDoOutput(true);
            try (OutputStream os = pairConn.getOutputStream()) {
                os.write("{}".getBytes(StandardCharsets.UTF_8));
            }
            int code = pairConn.getResponseCode();
            if (code != 200 && code != 201) {
                logs.appendSystem("Local pairing ticket failed: HTTP " + code);
                return null;
            }
            JSONObject pairRes = new JSONObject(StatusClient.readStream(pairConn.getInputStream()));
            return new LocalPairingTicket(
                    pairRes.optString("code", ""),
                    pairRes.optString("token", ""),
                    pairRes.optString("fingerprint", "")
            );
        } catch (Exception e) {
            logs.appendSystem("Local auto-pairing error: " + e.getMessage());
            return null;
        } finally {
            if (pairConn != null) {
                pairConn.disconnect();
            }
        }
    }
}
