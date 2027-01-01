package de.droidve.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.provider.Settings;
import android.view.View;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.RadioButton;
import android.widget.RadioGroup;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import java.util.List;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class MainActivity extends Activity {
    private static final int REQ_POST_NOTIFICATIONS = 1001;
    private ServerRecovery recovery;
    private static final int REQ_SCAN_QR = 1002;
    private static final long POLL_INTERVAL_MS = 2000L;

    private final ExecutorService bgExec = Executors.newCachedThreadPool();
    private final Handler mainHandler = new Handler(Looper.getMainLooper());

    // Containers
    private View viewJoin;
    private View viewStatus;

    // Join screen views
    private RadioGroup rgRole;
    private RadioButton rbWorker;
    private RadioButton rbControllerWorker;
    private TextView tvLocalRolePreview;
    private View cardDiscovery;
    private Button btnScanLan;
    private TextView tvDiscoveryStatus;
    private LinearLayout containerDiscovered;
    private EditText etNodeName;
    private View sectionWorkerInputs;
    private EditText etControllerUrl;
    private EditText etPairingCode;
    private Button btnPasteUri;
    private Button btnScanQr;
    private TextView tvTlsInfo;
    private CheckBox chkAutoBoot;
    private AlertDialog setupDialog;
    private EditText setupName;
    private CheckBox setupBoot;
    private Button setupNotifications, setupBattery;
    private Button btnJoinStart;
    private Button btnAllowNotifications;
    private TextView tvNotifState;
    private Button btnBatteryOpt;
    private TextView tvBatteryOptState;

    // Status screen views
    private TextView tvStatusNodeName;
    private TextView tvConnBadge;
    private TextView tvStatusRole;
    private TextView tvStatusControllerUrl;
    private TextView tvStatusLastError;
    private View cardLocalWebUi;
    private TextView tvLocalWebUiUrl;
    private TextView tvLocalWebUiCreds;
    private Button btnCopyLocalUrl;
    private Button btnCopyLocalPass;
    private TextView tvStatGuests;
    private TextView tvStatRam;
    private TextView tvStatBattery;
    private TextView tvStatTemp;
    private TextView tvGuestsEmpty;
    private LinearLayout containerGuests;
    private Button btnEmergencyStop;
    private Button btnReconnect;
    private Button btnResetLeave;
    private Button btnCopyLogs;
    private ScrollView scrollLogs;
    private TextView tvLogs;

    private String pendingToken = "";
    private String pendingFingerprint = "";
    private boolean pollingActive = false;

    private final Runnable pollTask = new Runnable() {
        @Override
        public void run() {
            if (!pollingActive) {
                return;
            }
            pollStatusOnce();
            mainHandler.postDelayed(this, POLL_INTERVAL_MS);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);
        bindViews();
        ServerRecovery.cleanAbandonedWork(this);
        recovery = new ServerRecovery(this);
        boolean resumed = recovery.resumePending();
        loadSavedFields();
        wireEvents();
        findViewById(R.id.server_recovery).setOnClickListener(v -> recovery.open());
        findViewById(R.id.open_dashboard).setOnClickListener(v -> openDashboard());
        if (resumed || ServerRecovery.pending(this).exists()) return;
        if (savedInstanceState == null && !Intent.ACTION_VIEW.equals(getIntent().getAction())) openDashboard();
        handleJoinIntent(getIntent());
        updateModeVisibility();

        if (!Prefs.isJoined(this) && !DroidVeService.isRunning()
                && !Intent.ACTION_VIEW.equals(getIntent().getAction()) && Prefs.getControllerUrl(this).isEmpty()) {
            rbControllerWorker.setChecked(true);
            if (savedInstanceState == null || savedInstanceState.getBoolean("setupOpen")) {
                showFirstRun(savedInstanceState);
            }
        }
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleJoinIntent(intent);
        if (!intent.getBooleanExtra("showNode",false) && !Intent.ACTION_VIEW.equals(intent.getAction())) openDashboard();
    }

    @Override
    protected void onResume() {
        super.onResume();
        updateChecklistBadges();
        updateModeVisibility();
        if (Prefs.isJoined(this) || DroidVeService.isRunning()) {
            startPolling();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        stopPolling();
    }

    @Override
    protected void onSaveInstanceState(Bundle state) {
        if (setupDialog != null && setupDialog.isShowing()) {
            state.putBoolean("setupOpen", true);
            state.putString("setupName", setupName.getText().toString());
            state.putBoolean("setupBoot", setupBoot.isChecked());
        }
        super.onSaveInstanceState(state);
    }

    @Override
    protected void onDestroy() {
        if (recovery != null) recovery.closeReview();
        if (setupDialog != null) setupDialog.dismiss();
        stopPolling();
        bgExec.shutdownNow();
        super.onDestroy();
    }

    private void bindViews() {
        viewJoin = findViewById(R.id.view_join);
        viewStatus = findViewById(R.id.view_status);

        rgRole = findViewById(R.id.rg_role);
        rbWorker = findViewById(R.id.rb_worker);
        rbControllerWorker = findViewById(R.id.rb_controller_worker);
        tvLocalRolePreview = findViewById(R.id.tv_local_role_preview);
        cardDiscovery = findViewById(R.id.card_discovery);
        btnScanLan = findViewById(R.id.btn_scan_lan);
        tvDiscoveryStatus = findViewById(R.id.tv_discovery_status);
        containerDiscovered = findViewById(R.id.container_discovered);
        etNodeName = findViewById(R.id.et_node_name);
        sectionWorkerInputs = findViewById(R.id.section_worker_inputs);
        etControllerUrl = findViewById(R.id.et_controller_url);
        etPairingCode = findViewById(R.id.et_pairing_code);
        btnPasteUri = findViewById(R.id.btn_paste_uri);
        btnScanQr = findViewById(R.id.btn_scan_qr);
        tvTlsInfo = findViewById(R.id.tv_tls_info);
        chkAutoBoot = findViewById(R.id.chk_auto_boot);
        btnJoinStart = findViewById(R.id.btn_join_start);
        btnAllowNotifications = findViewById(R.id.btn_allow_notifications);
        tvNotifState = findViewById(R.id.tv_notif_state);
        btnBatteryOpt = findViewById(R.id.btn_battery_opt);
        tvBatteryOptState = findViewById(R.id.tv_battery_opt_state);

        tvStatusNodeName = findViewById(R.id.tv_status_node_name);
        tvConnBadge = findViewById(R.id.tv_conn_badge);
        tvStatusRole = findViewById(R.id.tv_status_role);
        tvStatusControllerUrl = findViewById(R.id.tv_status_controller_url);
        tvStatusLastError = findViewById(R.id.tv_status_last_error);
        cardLocalWebUi = findViewById(R.id.card_local_webui);
        tvLocalWebUiUrl = findViewById(R.id.tv_local_webui_url);
        tvLocalWebUiCreds = findViewById(R.id.tv_local_webui_creds);
        btnCopyLocalUrl = findViewById(R.id.btn_copy_local_url);
        btnCopyLocalPass = findViewById(R.id.btn_copy_local_pass);
        tvStatGuests = findViewById(R.id.tv_stat_guests);
        tvStatRam = findViewById(R.id.tv_stat_ram);
        tvStatBattery = findViewById(R.id.tv_stat_battery);
        tvStatTemp = findViewById(R.id.tv_stat_temp);
        tvGuestsEmpty = findViewById(R.id.tv_guests_empty);
        containerGuests = findViewById(R.id.container_guests);
        btnEmergencyStop = findViewById(R.id.btn_emergency_stop);
        btnReconnect = findViewById(R.id.btn_reconnect);
        btnResetLeave = findViewById(R.id.btn_reset_leave);
        btnCopyLogs = findViewById(R.id.btn_copy_logs);
        scrollLogs = findViewById(R.id.scroll_logs);
        tvLogs = findViewById(R.id.tv_logs);
    }

    private void loadSavedFields() {
        etNodeName.setText(Prefs.getNodeName(this));
        etControllerUrl.setText(Prefs.getControllerUrl(this));
        etPairingCode.setText(Prefs.getPairingCode(this));
        pendingToken = Prefs.getPairingToken(this);
        pendingFingerprint = Prefs.getCaFingerprint(this);
        chkAutoBoot.setChecked(Prefs.isAutoStartBoot(this));

        if (Prefs.isLocalControllerMode(this)) {
            rbControllerWorker.setChecked(true);
        } else {
            rbWorker.setChecked(true);
        }
        updateRoleFormState();
        updateTlsInfoLabel();
    }

    private void wireEvents() {
        rgRole.setOnCheckedChangeListener(new RadioGroup.OnCheckedChangeListener() {
            @Override
            public void onCheckedChanged(RadioGroup group, int checkedId) {
                updateRoleFormState();
            }
        });

        btnScanLan.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                startLanScan();
            }
        });

        btnPasteUri.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pasteJoinUriFromClipboard();
            }
        });

        btnScanQr.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                launchQrScanner();
            }
        });

        btnAllowNotifications.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                requestNotificationPermission();
            }
        });

        btnBatteryOpt.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                requestIgnoreBatteryOptimizations();
            }
        });

        btnJoinStart.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                onJoinOrStartClicked();
            }
        });

        btnEmergencyStop.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Intent svc = new Intent(MainActivity.this, DroidVeService.class);
                svc.setAction(DroidVeService.ACTION_STOP);
                startService(svc);
                Toast.makeText(MainActivity.this, "Emergency stop triggered", Toast.LENGTH_SHORT).show();
                mainHandler.postDelayed(new Runnable() {
                    @Override
                    public void run() {
                        pollStatusOnce();
                    }
                }, 600);
            }
        });

        btnReconnect.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Intent svc = new Intent(MainActivity.this, DroidVeService.class);
                svc.setAction(DroidVeService.ACTION_RECONNECT);
                startForegroundService(svc);
                Toast.makeText(MainActivity.this, "Reconnecting agent...", Toast.LENGTH_SHORT).show();
                startPolling();
            }
        });

        btnResetLeave.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                new AlertDialog.Builder(MainActivity.this)
                        .setTitle("Reset / Leave Cluster?")
                        .setMessage("This stops the node service and clears saved pairing credentials. Local guest data remains in app storage until removed.")
                        .setNegativeButton("Cancel", null)
                        .setPositiveButton("Leave Cluster", new DialogInterface.OnClickListener() {
                            @Override
                            public void onClick(DialogInterface dialog, int which) {
                                stopPolling();
                                Intent svc = new Intent(MainActivity.this, DroidVeService.class);
                                svc.setAction(DroidVeService.ACTION_RESET);
                                startService(svc);
                                Prefs.clearClusterMembership(MainActivity.this);
                                pendingToken = "";
                                pendingFingerprint = "";
                                etPairingCode.setText("");
                                updateTlsInfoLabel();
                                updateModeVisibility();
                            }
                        })
                        .show();
            }
        });

        btnCopyLogs.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copyToClipboard("DroidVE Logs", tvLogs.getText().toString(), "Logs copied");
            }
        });

        btnCopyLocalUrl.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copyToClipboard("DroidVE Web UI URL", tvLocalWebUiUrl.getText().toString(), "Web UI URL copied");
            }
        });

        btnCopyLocalPass.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copyToClipboard("DroidVE Admin Password",
                        Prefs.getOrCreateLocalAdminPassword(MainActivity.this), "Admin password copied");
            }
        });
    }

    private void updateRoleFormState() {
        boolean localMode = rbControllerWorker.isChecked();
        cardDiscovery.setVisibility(localMode ? View.GONE : View.VISIBLE);
        sectionWorkerInputs.setVisibility(localMode ? View.GONE : View.VISIBLE);
        tvLocalRolePreview.setVisibility(localMode ? View.VISIBLE : View.GONE);
        if (localMode) {
            String lanUrl = "https://" + NetworkUtils.getPreferredLanIp() + ":8443";
            tvLocalRolePreview.setText(getString(R.string.role_local_hint) + "\nLAN Web UI: " + lanUrl);
            btnJoinStart.setText(R.string.btn_start_local);
        } else {
            btnJoinStart.setText(R.string.btn_join_start);
        }
    }

    private void updateTlsInfoLabel() {
        if (pendingFingerprint != null && !pendingFingerprint.isEmpty()) {
            tvTlsInfo.setText("Pinned Cluster CA: " + JoinUriParser.shortFingerprint(pendingFingerprint));
        } else {
            tvTlsInfo.setText("TLS: self-signed cluster cert (auto-trust until CA fingerprint pinned)");
        }
    }

    private void addSetupText(LinearLayout form, String message, int pad) {
        TextView text = new TextView(this);
        text.setText(message);
        text.setTextSize(15);
        text.setPadding(0, pad / 2, 0, pad / 4);
        form.addView(text);
    }

    private void showFirstRun(Bundle state) {
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        int pad = Math.round(22 * getResources().getDisplayMetrics().density);
        form.setPadding(pad, pad / 2, pad, 0);
        ScrollView scroll = new ScrollView(this);
        scroll.addView(form);
        addSetupText(form, "This device will manage and run your apps. The HTTPS dashboard is available on your local network. Remote access starts off.", pad);
        EditText name = setupName = new EditText(this);
        name.setHint("Server name");
        name.setSingleLine(true);
        name.setText(state == null ? etNodeName.getText() : state.getString("setupName"));
        name.setContentDescription("Server name");
        name.setSelectAllOnFocus(true);
        form.addView(name);
        String free = android.text.format.Formatter.formatFileSize(this, getFilesDir().getUsableSpace());
        addSetupText(form, "Internal storage · " + free + " free", pad);
        addSetupText(form, "On another device, sign in as admin. Find your generated password under Host → Node settings → Copy Pass.", pad);
        CheckBox boot = setupBoot = new CheckBox(this);
        boot.setText("Start DroidVE when Android starts");
        boot.setChecked(state == null ? chkAutoBoot.isChecked() : state.getBoolean("setupBoot"));
        form.addView(boot);
        addSetupText(form, "Optional Android settings help you monitor the server and keep it running in the background.", pad);
        setupNotifications = new Button(this);
        setupNotifications.setAllCaps(false);
        setupNotifications.setOnClickListener(v -> requestNotificationPermission());
        form.addView(setupNotifications);
        setupBattery = new Button(this);
        setupBattery.setAllCaps(false);
        setupBattery.setOnClickListener(v -> requestIgnoreBatteryOptimizations());
        form.addView(setupBattery);
        updateChecklistBadges();
        setupDialog = new AlertDialog.Builder(this).setTitle("Set up your home server")
                .setView(scroll)
                .setPositiveButton("Start server", (d, w) -> {
                    etNodeName.setText(name.getText());
                    chkAutoBoot.setChecked(boot.isChecked());
                    rbControllerWorker.setChecked(true);
                    onJoinOrStartClicked();
                })
                .setNeutralButton("Restore", (d, w) -> recovery.open())
                .setNegativeButton("Join a server", (d, w) -> {
                    rbWorker.setChecked(true);
                    startLanScan();
                }).show();
    }

    private void openDashboard() {
        if (ServerRecovery.busy.get() || ServerRecovery.pending(this).exists()) return;
        if (!Prefs.isJoined(this) || !Prefs.isLocalControllerMode(this)) return;
        if (!DroidVeService.isRunning()) {
            startForegroundService(new Intent(this, DroidVeService.class).setAction(DroidVeService.ACTION_START));
        }
        startActivity(new Intent(this, DashboardActivity.class).addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT));
    }

    private void updateModeVisibility() {
        findViewById(R.id.open_dashboard).setVisibility(
                Prefs.isJoined(this) && Prefs.isLocalControllerMode(this) ? View.VISIBLE : View.GONE);
        boolean showStatus = Prefs.isJoined(this) || DroidVeService.isRunning();
        viewJoin.setVisibility(showStatus ? View.GONE : View.VISIBLE);
        viewStatus.setVisibility(showStatus ? View.VISIBLE : View.GONE);

        if (showStatus) {
            boolean localMode = Prefs.isLocalControllerMode(this);
            tvStatusNodeName.setText(Prefs.getNodeName(this));
            tvStatusRole.setText(localMode ? "Role: Controller + Worker (Local)" : "Role: Worker Node");
            String ctrlUrl = localMode
                    ? "https://" + NetworkUtils.getPreferredLanIp() + ":8443 (local)"
                    : Prefs.getControllerUrl(this);
            tvStatusControllerUrl.setText(ctrlUrl.isEmpty() ? "Controller: auto-discover" : ctrlUrl);

            if (localMode) {
                cardLocalWebUi.setVisibility(View.VISIBLE);
                String lanUrl = "https://" + NetworkUtils.getPreferredLanIp() + ":8443";
                tvLocalWebUiUrl.setText(lanUrl);
                tvLocalWebUiCreds.setText("User: admin");
            } else {
                cardLocalWebUi.setVisibility(View.GONE);
            }
        }
    }

    private void onJoinOrStartClicked() {
        if (ServerRecovery.busy.get() || ServerRecovery.pending(this).exists()) return;
        String nodeName = etNodeName.getText().toString().trim();
        if (nodeName.isEmpty()) {
            nodeName = (Build.MODEL != null && !Build.MODEL.trim().isEmpty()) ? Build.MODEL.trim() : "android-node";
            etNodeName.setText(nodeName);
        }
        boolean localMode = rbControllerWorker.isChecked();
        Prefs.setRole(this, localMode ? Prefs.ROLE_CONTROLLER_WORKER : Prefs.ROLE_WORKER);
        Prefs.setNodeName(this, nodeName);
        Prefs.setAutoStartBoot(this, chkAutoBoot.isChecked());

        if (!localMode) {
            String ctrlUrl = etControllerUrl.getText().toString().trim();
            String code = etPairingCode.getText().toString().trim();
            if (ctrlUrl.isEmpty()) {
                Toast.makeText(this, "Enter Controller URL or tap a discovered LAN controller", Toast.LENGTH_LONG).show();
                return;
            }
            if (!ctrlUrl.startsWith("http://") && !ctrlUrl.startsWith("https://")) {
                ctrlUrl = "https://" + ctrlUrl;
                etControllerUrl.setText(ctrlUrl);
            }
            if (code.isEmpty()) {
                Toast.makeText(this, "Enter the 6-digit pairing code from Controller Web UI", Toast.LENGTH_LONG).show();
                return;
            }
            Prefs.setControllerUrl(this, ctrlUrl);
            Prefs.setPairingCode(this, code);
            Prefs.setPairingToken(this, pendingToken);
            Prefs.setCaFingerprint(this, pendingFingerprint);
        } else {
            Prefs.setControllerUrl(this, "https://127.0.0.1:8443");
            Prefs.setPairingCode(this, "");
            Prefs.setPairingToken(this, "");
            Prefs.getOrCreateLocalAdminPassword(this);
        }

        Prefs.setJoined(this, true);

        Intent svc = new Intent(this, DroidVeService.class);
        svc.setAction(DroidVeService.ACTION_START);
        startForegroundService(svc);

        updateModeVisibility();
        startPolling();
        if (localMode) openDashboard();
    }

    // --- LAN Discovery ---

    private void startLanScan() {
        btnScanLan.setEnabled(false);
        tvDiscoveryStatus.setText("Scanning LAN on UDP :48443...");
        containerDiscovered.removeAllViews();

        bgExec.execute(new Runnable() {
            @Override
            public void run() {
                final List<LanDiscovery.DiscoveredController> list = LanDiscovery.discover(MainActivity.this, 2200);
                mainHandler.post(new Runnable() {
                    @Override
                    public void run() {
                        btnScanLan.setEnabled(true);
                        renderDiscoveredControllers(list);
                    }
                });
            }
        });
    }

    private void renderDiscoveredControllers(List<LanDiscovery.DiscoveredController> list) {
        containerDiscovered.removeAllViews();
        if (list.isEmpty()) {
            tvDiscoveryStatus.setText("No controllers found on LAN yet. Make sure controller is running on the same Wi-Fi, or enter URL manually.");
            return;
        }
        tvDiscoveryStatus.setText("Found " + list.size() + " controller(s) — tap to select:");
        int pad = dp(10);
        int margin = dp(6);
        for (final LanDiscovery.DiscoveredController ctrl : list) {
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.VERTICAL);
            row.setBackgroundResource(R.drawable.bg_btn_secondary);
            row.setPadding(pad, pad, pad, pad);
            LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
            lp.bottomMargin = margin;
            row.setLayoutParams(lp);

            TextView title = new TextView(this);
            title.setText(ctrl.clusterName + (ctrl.version.isEmpty() ? "" : "  (" + ctrl.version + ")"));
            title.setTextColor(getColor(R.color.text_primary));
            title.setTextSize(14f);

            TextView sub = new TextView(this);
            String fpNote = ctrl.fingerprint.isEmpty()
                    ? "" : "\nCA: " + JoinUriParser.shortFingerprint(ctrl.fingerprint);
            sub.setText(ctrl.controllerUrl + fpNote);
            sub.setTextColor(getColor(R.color.accent_sky));
            sub.setTextSize(12f);

            row.addView(title);
            row.addView(sub);
            row.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    etControllerUrl.setText(ctrl.controllerUrl);
                    pendingFingerprint = ctrl.fingerprint;
                    updateTlsInfoLabel();
                    Toast.makeText(MainActivity.this, "Selected " + ctrl.controllerUrl, Toast.LENGTH_SHORT).show();
                }
            });
            containerDiscovered.addView(row);
        }
    }

    // --- Join URI & QR Scanning ---

    private void handleJoinIntent(Intent intent) {
        if (intent == null || intent.getData() == null) {
            return;
        }
        String raw = intent.getData().toString();
        if (applyJoinUri(raw)) {
            rbWorker.setChecked(true);
            updateRoleFormState();
            Toast.makeText(this, "Loaded Join URI", Toast.LENGTH_SHORT).show();
        }
    }

    private void pasteJoinUriFromClipboard() {
        ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm == null || !cm.hasPrimaryClip()) {
            Toast.makeText(this, "Clipboard is empty", Toast.LENGTH_SHORT).show();
            return;
        }
        ClipData clip = cm.getPrimaryClip();
        if (clip == null || clip.getItemCount() == 0) {
            Toast.makeText(this, "Clipboard is empty", Toast.LENGTH_SHORT).show();
            return;
        }
        CharSequence text = clip.getItemAt(0).coerceToText(this);
        if (text == null || !applyJoinUri(text.toString())) {
            Toast.makeText(this, "Clipboard does not contain a droidve://join URI or controller URL", Toast.LENGTH_LONG).show();
            return;
        }
        Toast.makeText(this, "Join URI pasted", Toast.LENGTH_SHORT).show();
    }

    private boolean applyJoinUri(String raw) {
        JoinUriParser.ParsedJoin parsed = JoinUriParser.parse(raw);
        if (parsed == null) {
            return false;
        }
        if (!parsed.url.isEmpty()) {
            etControllerUrl.setText(parsed.url);
        }
        if (!parsed.code.isEmpty()) {
            etPairingCode.setText(parsed.code);
        }
        if (!parsed.token.isEmpty()) {
            pendingToken = parsed.token;
        }
        if (!parsed.fingerprint.isEmpty()) {
            pendingFingerprint = parsed.fingerprint;
        }
        updateTlsInfoLabel();
        return true;
    }

    private void launchQrScanner() {
        Intent scanIntent = new Intent("com.google.zxing.client.android.SCAN");
        scanIntent.putExtra("SCAN_MODE", "QR_CODE_MODE");
        if (scanIntent.resolveActivity(getPackageManager()) != null) {
            startActivityForResult(scanIntent, REQ_SCAN_QR);
        } else {
            new AlertDialog.Builder(this)
                    .setTitle("No QR Scanner App Found")
                    .setMessage("No compatible barcode scanner app is installed.\n\nYou can either:\n• Scan the QR code with your Android Camera app (opens droidve://join directly)\n• Copy the Join URI from the Web UI and tap 'Paste Join URI'\n• Type the 6-digit pairing code directly.")
                    .setPositiveButton("Paste Join URI", new DialogInterface.OnClickListener() {
                        @Override
                        public void onClick(DialogInterface dialog, int which) {
                            pasteJoinUriFromClipboard();
                        }
                    })
                    .setNegativeButton("OK", null)
                    .show();
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (recovery != null && recovery.result(requestCode, resultCode, data)) return;
        if (requestCode == REQ_SCAN_QR && resultCode == RESULT_OK && data != null) {
            String contents = data.getStringExtra("SCAN_RESULT");
            if (contents != null && applyJoinUri(contents)) {
                Toast.makeText(this, "QR code loaded", Toast.LENGTH_SHORT).show();
            } else {
                Toast.makeText(this, "Scanned QR is not a DroidVE Join URI", Toast.LENGTH_LONG).show();
            }
        }
    }

    // --- One-Time Setup Checklist ---

    private void requestNotificationPermission() {
        if (Build.VERSION.SDK_INT >= 33) {
            if (checkSelfPermission("android.permission.POST_NOTIFICATIONS") != PackageManager.PERMISSION_GRANTED) {
                requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"}, REQ_POST_NOTIFICATIONS);
                return;
            }
        }
        Toast.makeText(this, "Notifications already allowed", Toast.LENGTH_SHORT).show();
        updateChecklistBadges();
    }

    private void requestIgnoreBatteryOptimizations() {
        PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
        if (pm != null && pm.isIgnoringBatteryOptimizations(getPackageName())) {
            Toast.makeText(this, "Battery optimization already disabled", Toast.LENGTH_SHORT).show();
            updateChecklistBadges();
            return;
        }
        try {
            Intent intent = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS);
            intent.setData(Uri.parse("package:" + getPackageName()));
            startActivity(intent);
        } catch (Exception e) {
            try {
                startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            } catch (Exception ignored) {
                Toast.makeText(this, "Open Android Battery settings to set DroidVE to Unrestricted", Toast.LENGTH_LONG).show();
            }
        }
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_POST_NOTIFICATIONS) {
            updateChecklistBadges();
        }
    }

    private void updateChecklistBadges() {
        boolean notifGranted = Build.VERSION.SDK_INT < 33
                || checkSelfPermission("android.permission.POST_NOTIFICATIONS") == PackageManager.PERMISSION_GRANTED;
        tvNotifState.setText(notifGranted ? "Granted" : "Needed");
        tvNotifState.setTextColor(getColor(notifGranted ? R.color.status_green : R.color.status_amber));

        PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
        boolean batteryExempt = pm != null && pm.isIgnoringBatteryOptimizations(getPackageName());
        if (setupNotifications != null) {
            setupNotifications.setText(notifGranted ? "Notifications allowed" : "Allow notifications");
            setupNotifications.setEnabled(!notifGranted);
            setupBattery.setText(batteryExempt ? "Battery optimization disabled" : "Allow background activity");
            setupBattery.setEnabled(!batteryExempt);
        }
        tvBatteryOptState.setText(batteryExempt ? "Exempt" : "Recommended");
        tvBatteryOptState.setTextColor(getColor(batteryExempt ? R.color.status_green : R.color.status_amber));
    }

    // --- Status Polling ---

    private void startPolling() {
        if (pollingActive) {
            return;
        }
        pollingActive = true;
        mainHandler.removeCallbacks(pollTask);
        mainHandler.post(pollTask);
    }

    private void stopPolling() {
        pollingActive = false;
        mainHandler.removeCallbacks(pollTask);
    }

    private void pollStatusOnce() {
        bgExec.execute(new Runnable() {
            @Override
            public void run() {
                final StatusClient.NodeStatus status = StatusClient.fetch();
                final String logs = DroidVeService.getLogSnapshot(MainActivity.this);
                final boolean svcRunning = DroidVeService.isRunning();
                final String exitMsg = DroidVeService.getLastExitMessage();
                final String fingerprint = svcRunning && Prefs.isLocalControllerMode(MainActivity.this)
                        ? LocalDashboard.serverFingerprint(MainActivity.this) : "";
                mainHandler.post(new Runnable() {
                    @Override
                    public void run() {
                        renderStatus(status, logs, svcRunning, exitMsg);
                        if (Prefs.isLocalControllerMode(MainActivity.this)) {
                            String details = fingerprint.isEmpty()
                                    ? "User: admin\nDashboard certificate unavailable"
                                    : "User: admin\nDashboard certificate · SHA-256\n" + fingerprint;
                            if (!details.contentEquals(tvLocalWebUiCreds.getText())) {
                                tvLocalWebUiCreds.setText(details);
                            }
                        }
                    }
                });
            }
        });
    }

    private void renderStatus(StatusClient.NodeStatus st, String logs, boolean svcRunning, String exitMsg) {
        // Connection badge
        if (st.reachable && st.connected) {
            setBadge(tvConnBadge, "Connected", R.color.status_green);
        } else if (st.reachable && !st.approved && st.lastError.toLowerCase(Locale.US).contains("approval")) {
            setBadge(tvConnBadge, "Awaiting Approval", R.color.status_amber);
        } else if (svcRunning) {
            setBadge(tvConnBadge, "Reconnecting", R.color.status_amber);
        } else {
            setBadge(tvConnBadge, "Stopped", R.color.status_red);
        }

        if (st.reachable && !st.nodeName.isEmpty()) {
            tvStatusNodeName.setText(st.nodeName);
        }
        if (st.reachable && !st.controllerUrl.isEmpty() && !Prefs.isLocalControllerMode(this)) {
            tvStatusControllerUrl.setText(st.controllerUrl);
        }

        String errToShow = !st.lastError.isEmpty() ? st.lastError : exitMsg;
        if (errToShow != null && !errToShow.isEmpty() && !(st.reachable && st.connected)) {
            tvStatusLastError.setVisibility(View.VISIBLE);
            tvStatusLastError.setText(errToShow);
        } else {
            tvStatusLastError.setVisibility(View.GONE);
        }

        // Telemetry (with Android BatteryManager fallback if sysfs blocked by SELinux)
        int running = st.runningGuestCount();
        int total = st.instances.size();
        tvStatGuests.setText(running + " running / " + total + " total");

        if (st.ramTotalMb > 0) {
            tvStatRam.setText(st.ramUsedMb + " / " + st.ramTotalMb + " MB");
        } else {
            tvStatRam.setText("—");
        }

        int battPct = st.batteryPct;
        boolean charging = st.charging;
        double tempC = st.tempC;
        if (battPct < 0 || tempC <= 0.0) {
            Intent batt = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (batt != null) {
                if (battPct < 0) {
                    int level = batt.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                    int scale = batt.getIntExtra(BatteryManager.EXTRA_SCALE, 100);
                    if (level >= 0 && scale > 0) {
                        battPct = (level * 100) / scale;
                    }
                    int stVal = batt.getIntExtra(BatteryManager.EXTRA_STATUS, -1);
                    charging = (stVal == BatteryManager.BATTERY_STATUS_CHARGING
                            || stVal == BatteryManager.BATTERY_STATUS_FULL);
                }
                if (tempC <= 0.0) {
                    int tenths = batt.getIntExtra(BatteryManager.EXTRA_TEMPERATURE, 0);
                    if (tenths > 0) {
                        tempC = tenths / 10.0;
                    }
                }
            }
        }

        if (battPct >= 0) {
            tvStatBattery.setText(battPct + "%" + (charging ? " · Charging" : ""));
        } else {
            tvStatBattery.setText("—");
        }
        if (tempC > 0.0) {
            tvStatTemp.setText(String.format(Locale.US, "%.1f °C", tempC));
        } else {
            tvStatTemp.setText("—");
        }

        // Guest list
        containerGuests.removeAllViews();
        if (st.instances.isEmpty()) {
            tvGuestsEmpty.setVisibility(View.VISIBLE);
        } else {
            tvGuestsEmpty.setVisibility(View.GONE);
            int pad = dp(10);
            int margin = dp(6);
            for (StatusClient.GuestStatus g : st.instances) {
                LinearLayout row = new LinearLayout(this);
                row.setOrientation(LinearLayout.VERTICAL);
                row.setBackgroundResource(R.drawable.bg_btn_secondary);
                row.setPadding(pad, pad, pad, pad);
                LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                        LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
                lp.bottomMargin = margin;
                row.setLayoutParams(lp);

                TextView top = new TextView(this);
                top.setText(g.name + "   [" + g.status + "]");
                top.setTextColor(getColor("RUNNING".equalsIgnoreCase(g.status)
                        ? R.color.status_green : R.color.text_primary));
                top.setTextSize(13f);

                StringBuilder details = new StringBuilder();
                if (!g.adapter.isEmpty()) {
                    details.append(g.adapter);
                }
                if (g.ramMb > 0) {
                    if (details.length() > 0) details.append(" · ");
                    details.append(g.ramMb).append(" MiB");
                }
                if (!g.portsSummary.isEmpty()) {
                    if (details.length() > 0) details.append(" · ");
                    details.append("ports: ").append(g.portsSummary);
                }
                TextView sub = new TextView(this);
                sub.setText(details.length() > 0 ? details.toString() : g.id);
                sub.setTextColor(getColor(R.color.text_secondary));
                sub.setTextSize(11f);

                row.addView(top);
                row.addView(sub);
                containerGuests.addView(row);
            }
        }

        // Live logs
        String currentText = tvLogs.getText().toString();
        String nextText = (logs == null || logs.isEmpty()) ? "(waiting for agent output...)" : logs;
        if (!nextText.equals(currentText)) {
            tvLogs.setText(nextText);
            scrollLogs.post(new Runnable() {
                @Override
                public void run() {
                    scrollLogs.scrollTo(0, tvLogs.getHeight());
                }
            });
        }
    }

    private void setBadge(TextView tv, String label, int colorRes) {
        tv.setText(label);
        GradientDrawable gd = new GradientDrawable();
        gd.setShape(GradientDrawable.RECTANGLE);
        gd.setCornerRadius(dp(999));
        gd.setColor(getColor(colorRes));
        tv.setBackground(gd);
    }

    private void copyToClipboard(String label, String text, String toastMsg) {
        ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm != null) {
            cm.setPrimaryClip(ClipData.newPlainText(label, text));
            Toast.makeText(this, toastMsg, Toast.LENGTH_SHORT).show();
        }
    }

    private int dp(int value) {
        float density = getResources().getDisplayMetrics().density;
        return Math.round(value * density);
    }
}
