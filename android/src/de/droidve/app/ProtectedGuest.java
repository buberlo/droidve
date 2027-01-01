package de.droidve.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.pm.PackageManager;
import android.os.Build;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import java.io.FileDescriptor;
import android.system.virtualmachine.VirtualMachine;
import android.system.virtualmachine.VirtualMachineCustomImageConfig;
import android.system.virtualmachine.VirtualMachineCallback;
import android.system.virtualmachine.VirtualMachineConfig;
import android.system.virtualmachine.VirtualMachineManager;

import java.io.File;
import java.io.InputStream;
import android.os.ParcelFileDescriptor;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

// Keep the optional System API references in nested classes for ordinary Android builds.
final class ProtectedGuest {
    private static final String MANAGE = "android.permission.MANAGE_VIRTUAL_MACHINE";
    private static final String CUSTOM = "android.permission.USE_CUSTOM_VIRTUAL_MACHINE";
    private static final AtomicBoolean busy = new AtomicBoolean();

    // Check access from this APK's actual SELinux domain. No VM ioctl or device data.
    private static String gunyahAccess() {
        String result;
        try {
            FileDescriptor fd = Os.open("/dev/gunyah",
                    OsConstants.O_RDWR | OsConstants.O_CLOEXEC | OsConstants.O_NOFOLLOW, 0);
            try {
                result = "Device opened. Guest boot support is unverified.";
            } finally {
                Os.close(fd);
            }
        } catch (ErrnoException e) {
            String symbol = OsConstants.errnoName(e.errno);
            result = Os.strerror(e.errno) + " (" + (symbol == null ? e.errno : symbol) + ")";
        } catch (SecurityException e) {
            result = "Access denied by Android";
        }
        android.util.Log.i("DroidVE-AVF", "Direct /dev/gunyah access from app PID "
                + android.os.Process.myPid() + ": " + result);
        return result;
    }

    static void show(Activity host) {
        boolean framework = Build.VERSION.SDK_INT >= 34 &&
                host.getPackageManager().hasSystemFeature("android.software.virtualization_framework");
        boolean access = host.checkSelfPermission(MANAGE) == PackageManager.PERMISSION_GRANTED;
        boolean kvm = new File("/dev/kvm").exists();
        boolean custom = host.checkSelfPermission(CUSTOM) == PackageManager.PERMISSION_GRANTED;
        String capabilities = "Unavailable";
        if (framework && access) {
            try {
                capabilities = Api.capabilities(host);
            } catch (RuntimeException | LinkageError unavailable) {
                capabilities = "Could not query Android";
            }
        }
        String report = "Custom VM permission · " + (custom ? "Granted" : "Not granted")
                + "\nAndroid VM types · " + capabilities;
        android.util.Log.i("DroidVE-AVF", report.replace('\n', ' '));
        String status = report + "\nDirect Gunyah access · " + gunyahAccess() + "\n\nISO guests\n" + (kvm ? "Check KVM availability in New Guest." :
                "No KVM device. Debian and Windows ISO boot is unavailable.") +
                "\n\nProtected Microdroid\n";
        String message;
        if (!framework) message = "Android VM services are unavailable on this device.";
        else if (!access) message = "Android reserves VM management for authorized apps. DroidVE has no access on this firmware.";
        else message = "Run two independent ARM64 guests one at a time, or restart one guest to test storage. All test disks are temporary.";
        AlertDialog.Builder ui = new AlertDialog.Builder(host)
                .setTitle("Host virtualization")
                .setMessage(status + message + "\n\nNative ARM64 services remain available.")
                .setNegativeButton("Close", null);
        if (access && framework) {
            ui.setPositiveButton("Run in sequence", (d, w) -> test(host, true));
            ui.setNeutralButton("Storage test", (d, w) -> test(host, false));
        }
        android.widget.LinearLayout actions = new android.widget.LinearLayout(host);
        actions.setOrientation(android.widget.LinearLayout.VERTICAL);
        AlertDialog dialog = ui.setView(actions).create();
        android.widget.Button nt = new android.widget.Button(host);
        nt.setText("Test NT executive (experimental)");
        nt.setOnClickListener(v -> { dialog.dismiss(); NtExecutive.show(host); });
        actions.addView(nt);
        if (access && custom && framework && new File(host.getFilesDir(), "avf-test/vmlinuz").isFile()) {
            android.widget.Button images = new android.widget.Button(host);
            images.setText("Test Debian and Windows via Android VM API");
            images.setOnClickListener(v -> { dialog.dismiss(); testImages(host); });
            actions.addView(images);
        }
        dialog.show();
    }

    private static void testImages(Activity host) {
        if (!busy.compareAndSet(false, true)) return;
        AlertDialog progress = new AlertDialog.Builder(host).setTitle("Android VM API")
                .setMessage("Checking Debian and Windows ARM64 using read-only media…")
                .setCancelable(false).show();
        Context app = host.getApplicationContext();
        new Thread(() -> {
            StringBuilder report = new StringBuilder();
            try {
                for (boolean windows : new boolean[]{false, true}) {
                    String label = windows ? "Windows 11 ARM64 · UEFI" : "Debian ARM64 · kernel + initrd";
                    String result;
                    try {
                        result = Images.launch(app, windows);
                    } catch (LinkageError e) {
                        android.util.Log.w("DroidVE-AVF", label + " API unavailable", e);
                        result = "Android custom image API unavailable (" + e.getClass().getSimpleName() + ")";
                    } catch (Exception e) {
                        android.util.Log.w("DroidVE-AVF", label + " failed", e);
                        result = e.getClass().getSimpleName() + ": " + e.getMessage();
                    }
                    android.util.Log.i("DroidVE-AVF", label + " · " + result);
                    report.append(label).append("\n").append(result).append("\n\n");
                }
            } finally {
                busy.set(false);
            }
            host.runOnUiThread(() -> {
                if (host.isFinishing() || host.isDestroyed()) return;
                progress.dismiss();
                new AlertDialog.Builder(host).setTitle("Android VM API")
                        .setMessage(report.toString().trim()).setPositiveButton("Close", null).show();
            });
        }, "avf-images").start();
    }

    private static final class Images {
        static String input(Context app, String path) throws Exception {
            File f = new File(app.getFilesDir(), path);
            if (!f.isFile() || !f.canRead() || f.length() == 0)
                throw new IllegalStateException("Missing " + f.getName());
            android.util.Log.i("DroidVE-AVF", "Read-only input " + f.getName() + " bytes=" + f.length());
            return f.getAbsolutePath();
        }

        static String launch(Context app, boolean windows) throws Exception {
            String iso = input(app, "controller/vms/media/" + (windows ? "win11-arm64-de-test.iso" : "debian-arm64.iso"));
            String boot = input(app, windows ? "qemu/edk2-aarch64-code.fd" : "avf-test/vmlinuz");
            String initrd = windows ? null : input(app, "avf-test/initrd.gz");
            VirtualMachineManager manager = Api.manager(app);
            String name = "dve-image-" + UUID.randomUUID();
            android.util.Log.i("DroidVE-AVF", "Building protected custom configuration " + name);
            VirtualMachineCustomImageConfig.Builder image = new VirtualMachineCustomImageConfig.Builder();
            image.setName(name);
            if (windows) image.setBootloaderPath(boot);
            else image.setKernelPath(boot).setInitrdPath(initrd);
            image.addDisk(VirtualMachineCustomImageConfig.Disk.RODisk(iso));
            VirtualMachineConfig config = new VirtualMachineConfig.Builder(app)
                    .setCustomImageConfig(image.build()).setProtectedVm(true)
                    .setMemoryBytes((windows ? 4096L : 1024L) << 20).build();
            android.util.Log.i("DroidVE-AVF", "Creating " + name);
            VirtualMachine vm = manager.create(name, config);
            try (vm) {
                Boot callback = new Boot();
                vm.setCallback(Runnable::run, callback);
                android.util.Log.i("DroidVE-AVF", "Requesting run " + name);
                vm.run();
                if (callback.stopped.await(25, TimeUnit.SECONDS))
                    return "Stopped · reason " + callback.reason + ", error " + callback.error + ", exit " + callback.exit;
                return "No stop event after 25 seconds. OS boot unverified. Test closed.";
            } finally {
                manager.delete(name);
            }
        }
    }

    private static void test(Activity host, boolean sequence) {
        if (!busy.compareAndSet(false, true)) return;
        AlertDialog progress = new AlertDialog.Builder(host).setTitle("Protected Microdroid")
                .setMessage(sequence ? "Starting guest A, then guest B…" : "Testing snapshot storage across two boots…").setCancelable(false).show();
        Context app = host.getApplicationContext();
        new Thread(() -> {
            String result;
            try {
                if (sequence) {
                    Api.sequence(app);
                    result = "Two independent protected VMs completed in sequence. Both ARM64 guests created and restored their own snapshots. Both test disks were removed.";
                } else {
                    String fingerprint = Api.run(app);
                    result = "Two protected boots passed. The same snapshot was restored from encrypted storage.\n\nSHA-256 · " + fingerprint.substring(0, 16) + "…";
                }
            } catch (SecurityException e) {
                result = "Android denied VM management for DroidVE.";
            } catch (LinkageError e) {
                result = "The Android VM API is unavailable to this app.";
            } catch (Exception e) {
                android.util.Log.w("DroidVE-AVF", "Launch failed", e);
                result = "Protected guest test failed. " + e.getClass().getSimpleName();
                if (e instanceof IllegalStateException) result += " · " + e.getMessage();
            } finally {
                busy.set(false);
            }
            String text = result;
            host.runOnUiThread(() -> {
                if (host.isFinishing() || host.isDestroyed()) return;
                progress.dismiss();
                new AlertDialog.Builder(host).setTitle("Protected Microdroid")
                        .setMessage(text).setPositiveButton("Close", null).show();
            });
        }, "protected-guest").start();
    }

    private static final class Api {
        static String capabilities(Context context) {
            VirtualMachineManager manager = context.getSystemService(VirtualMachineManager.class);
            if (manager == null) return "Unavailable";
            switch (manager.getCapabilities() & 3) {
                case 1: return "Protected only";
                case 2: return "Non-protected only";
                case 3: return "Protected and non-protected";
                default: return "None";
            }
        }

        static VirtualMachineManager manager(Context context) {
            VirtualMachineManager manager = context.getSystemService(VirtualMachineManager.class);
            if (manager == null || (manager.getCapabilities() & 1) == 0)
                throw new IllegalStateException("Protected VMs unavailable");
            return manager;
        }

        static VirtualMachineConfig config(Context context) {
            // Android verifies the package installed by PackageManager.
            return new VirtualMachineConfig.Builder(context)
                    .setProtectedVm(true).setPayloadBinaryName("libdveprobe.so")
                    .setMemoryBytes(512L << 20).setEncryptedStorageBytes(32L << 20).build();
        }

        static void sequence(Context context) throws Exception {
            VirtualMachineManager manager = manager(context);
            VirtualMachineConfig config = config(context);
            String a = "dve-" + UUID.randomUUID();
            String b = "dve-" + UUID.randomUUID();
            // The Astra must release the active VM before starting the next one.
            try (VirtualMachine first = manager.create(a, config)) {
                String one = boot(first, "created");
                android.util.Log.i("DroidVE-AVF", "Guest A stopped " + a);
                try (VirtualMachine second = manager.create(b, config)) {
                    String two = boot(second, "created");
                    android.util.Log.i("DroidVE-AVF", "Guest B stopped " + b);
                    if (one.equals(two)) throw new IllegalStateException("Duplicate guest data");
                    if (!one.equals(boot(first, "reopened")) || !two.equals(boot(second, "reopened")))
                        throw new IllegalStateException("Guest storage mismatch");
                } finally {
                    manager.delete(b);
                }
            } finally {
                manager.delete(a);
            }
            android.util.Log.i("DroidVE-AVF", "Sequence A B A B verified and removed");
        }

        static String run(Context context) throws Exception {
            VirtualMachineManager manager = manager(context);
            String name = "dve-" + UUID.randomUUID();
            VirtualMachine vm = manager.create(name, config(context));
            try (vm) {
                String created = boot(vm, "created");
                String restored = boot(vm, "reopened");
                if (!created.equals(restored)) throw new IllegalStateException("Snapshot changed");
                return restored;
            } finally {
                manager.delete(name);
            }
        }

        static String boot(VirtualMachine vm, String expected) throws Exception {
            Boot callback = new Boot();
            vm.setCallback(Runnable::run, callback);
            vm.run();
            if (!callback.started.await(40, TimeUnit.SECONDS) || !callback.ready)
                throw new IllegalStateException("Guest did not become ready · stop " + callback.reason + ", exit " + callback.exit);
            byte[] line = new byte[96];
            int n = 0;
            try (InputStream input = new ParcelFileDescriptor.AutoCloseInputStream(vm.connectVsock(4050))) {
                int count;
                while (n < line.length && (count = input.read(line, n, line.length - n)) > 0) {
                    n += count;
                    if (line[n-1] == '\n') break;
                }
            }
            callback.await();
            String receipt = new String(line, 0, n, StandardCharsets.US_ASCII).trim();
            if (!receipt.matches(expected + " [0-9a-f]{64}"))
                throw new IllegalStateException("Missing " + expected + " receipt");
            android.util.Log.i("DroidVE-AVF", "Protected snapshot " + receipt);
            return receipt.substring(expected.length() + 1);
        }
    }

    private static final class Boot implements VirtualMachineCallback {
        private final CountDownLatch started = new CountDownLatch(1);
        private final CountDownLatch stopped = new CountDownLatch(1);
        private volatile int exit = -1, reason = -1, error = -1;
        private volatile boolean ready;
        public void onPayloadStarted(VirtualMachine vm) {}
        public void onPayloadReady(VirtualMachine vm) { ready = true; started.countDown(); }
        public void onPayloadFinished(VirtualMachine vm, int code) { exit = code; }
        public void onError(VirtualMachine vm, int code, String message) { error = code; }
        public void onStopped(VirtualMachine vm, int why) { reason = why; started.countDown(); stopped.countDown(); }
        void await() throws InterruptedException {
            if (!stopped.await(45, TimeUnit.SECONDS)) throw new IllegalStateException("Boot timed out");
            if (!ready || exit != 0 || reason != 3 || error != -1)
                throw new IllegalStateException("Stop " + reason + ", exit " + exit + ", error " + error);
        }
    }
}
