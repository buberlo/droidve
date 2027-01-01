package de.droidve.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.text.InputType;
import android.util.Xml;
import android.widget.*;
import org.json.JSONObject;
import org.json.JSONArray;
import java.util.LinkedHashMap;
import org.xmlpull.v1.XmlPullParser;
import java.io.*;

import java.nio.file.Files;
import java.nio.charset.StandardCharsets;

import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.LongConsumer;

// Device-local cold backups. Never put passwords in Intent extras, command
// arguments, saved state or the server log.
final class ServerRecovery {
    static final AtomicBoolean busy = new AtomicBoolean();
    private static final int EXPORT = 2401, IMPORT = 2402;
    private final MainActivity activity;
    private JSONObject settings;

    ServerRecovery(MainActivity activity) { this.activity = activity; }
    static AlertDialog sourceChangedDialog(android.content.Context context) {
        return new AlertDialog.Builder(context).setTitle("Backup stopped")
            .setMessage("A removable drive, folder or file changed or became unavailable.\n\n"
                + "Discard the incomplete backup. Reconnect the original drive, check the selected folders and start a new backup.")
            .setPositiveButton("OK", null).create();
    }

    private void notice(String text) {
        if (!activity.isFinishing() && !activity.isDestroyed())
            new AlertDialog.Builder(activity).setTitle("Server recovery").setMessage(text)
                .setPositiveButton("OK", null).show();
    }
    private EditText field(LinearLayout view, String hint) {
        EditText text = new EditText(activity);
        text.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        text.setHint(hint);
        text.setSaveEnabled(false);
        view.addView(text);
        return text;
    }
    static abstract class NetworkSource extends LinearLayout {
        NetworkSource(LinearLayout parent) {
            super(parent.getContext());
            setOrientation(VERTICAL);
        }

        abstract JSONObject rule() throws Exception;

        final EditText input(String hint, int type) {
            EditText field = new EditText(getContext());
            field.setHint(hint);
            field.setSingleLine(true);
            field.setInputType(type);
            field.setSaveEnabled(false);
            addView(field);
            return field;
        }

    }

    static final class BlockSource extends NetworkSource {
        final EditText host, port, target, lun, label, initiator, user, password;
        final CheckBox reference, offline;

        BlockSource(LinearLayout parent) {
            super(parent);
            int plain = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            host = input("Private server IPv4", plain);
            port = input("iSCSI port · default 3260", InputType.TYPE_CLASS_NUMBER);
            target = input("Target IQN", plain);
            lun = input("LUN · default 0", InputType.TYPE_CLASS_NUMBER);
            label = input("DroidVE disk ID · iSCSI-…", plain);
            reference = new CheckBox(getContext());
            reference.setText("Mount only · save the reference without disk data");
            reference.setSaveEnabled(false);
            addView(reference);
            initiator = input("Initiator IQN", plain);
            user = input("CHAP user (optional)", plain);
            password = input("CHAP password", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
            offline = new CheckBox(getContext());
            offline.setText("All writers are stopped. Copy the entire dedicated DroidVE disk.");
            offline.setSaveEnabled(false);
            addView(offline);
            reference.setOnCheckedChangeListener((button, checked) -> {
                for (EditText field : new EditText[]{initiator, user, password}) {
                    field.setVisibility(checked ? GONE : VISIBLE);
                    if (checked) field.setText("");
                }
                offline.setChecked(false);
                offline.setVisibility(checked ? GONE : VISIBLE);
            });
            Button remove = new Button(getContext());
            remove.setText("Remove iSCSI disk");
            remove.setOnClickListener(v -> parent.removeView(this));
            addView(remove);
            parent.addView(this);
        }

        JSONObject rule() throws Exception {
            String address = host.getText().toString().trim();
            String id = label.getText().toString().trim();
            String iqn = target.getText().toString().trim();
            int number = port.length()==0 ? 3260 : Integer.parseInt(port.getText().toString());
            int unit = lun.length()==0 ? 0 : Integer.parseInt(lun.getText().toString());
            if (!android.util.Patterns.IP_ADDRESS.matcher(address).matches() || address.contains(":") ||
                    number < 1 || number > 65535 || unit < 0 || unit > 65535 ||
                    !id.matches("iSCSI-[a-f0-9]{32}") || !iqn.startsWith("iqn."))
                throw new IllegalArgumentException();
            JSONObject result = new JSONObject().put("Host",address).put("Port",number)
                    .put("Share",iqn).put("Label",id).put("LUN",unit).put("MountOnly",reference.isChecked());
            if (reference.isChecked()) return result;
            String source = initiator.getText().toString().trim();
            if (!offline.isChecked() || !source.startsWith("iqn.") || (user.length()==0)!=(password.length()==0))
                throw new IllegalArgumentException();
            return result.put("OfflineConfirmed",true).put("Initiator",source)
                    .put("User",user.getText().toString()).put("Password",password.getText().toString());
        }
    }

    static final class NetworkFolder extends NetworkSource {
        final EditText host, port, share, folder, domain, user, password;
        final CheckBox reference;
        final boolean nfs;

        NetworkFolder(LinearLayout parent) { this(parent, false); }

        NetworkFolder(LinearLayout parent, boolean nfs) {
            super(parent);
            this.nfs = nfs;
            int plain = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            host = input("Private server IPv4", plain);
            port = input(nfs ? "NFS port · blank for automatic discovery" : "SMB port · default 445", InputType.TYPE_CLASS_NUMBER);
            share = input(nfs ? "Export path (e.g. /photos)" : "Share name", plain);
            folder = input("Relative folder or . for the entire share", plain);
            reference = new CheckBox(getContext());
            reference.setText("Mount only · save the path without files");
            reference.setSaveEnabled(false);
            addView(reference);
            domain = input("Domain (optional)", plain);
            if (nfs) domain.setVisibility(GONE);
            user = input(nfs ? "User ID (UID)" : "SMB user", nfs ? InputType.TYPE_CLASS_NUMBER : plain);
            password = nfs ? input("Group ID (GID)", InputType.TYPE_CLASS_NUMBER) : input("SMB password", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
            reference.setOnCheckedChangeListener((button, checked) -> {
                for (EditText field : new EditText[]{domain, user, password}) {
                    field.setVisibility(checked || nfs && field == domain ? GONE : VISIBLE);
                    if (checked) field.setText("");
                }
            });
            Button remove = new Button(getContext());
            remove.setText(nfs ? "Remove NFS folder" : "Remove SMB folder");
            remove.setOnClickListener(v -> parent.removeView(this));
            addView(remove);
            parent.addView(this);
        }

        JSONObject rule() throws Exception {
            String address = host.getText().toString().trim();
            String name = share.getText().toString().trim();
            String path = folder.getText().toString().trim();
            String number = port.getText().toString().trim();
            int value = number.isEmpty() ? (nfs ? 0 : 445) : Integer.parseInt(number);
            if (!android.util.Patterns.IP_ADDRESS.matcher(address).matches() || address.contains(":") ||
                    (value < 1 && !(nfs && number.isEmpty())) || nfs && !name.startsWith("/") || value > 65535 || name.isEmpty() || path.isEmpty() || path.startsWith("/")
                    || path.contains("\\") || java.util.Arrays.asList(path.split("/")).contains(".."))
                throw new IllegalArgumentException();
            JSONObject result = new JSONObject().put("Host",address).put("Port",value)
                    .put("Share",name).put("Folder",path).put("MountOnly",reference.isChecked());
            if (!reference.isChecked()) {
                if (user.length()==0 || password.length()==0) throw new IllegalArgumentException();
                if (nfs) {
                    long uid = Long.parseLong(user.getText().toString());
                    long gid = Long.parseLong(password.getText().toString());
                    if (uid <= 0 || gid <= 0 || uid > 0xffffffffL || gid > 0xffffffffL)
                        throw new IllegalArgumentException();
                    return result.put("UID", uid).put("GID", gid);
                }
                result.put("User",user.getText().toString()).put("Password",password.getText().toString())
                        .put("Domain",domain.getText().toString());
            }
            return result;
        }
    }

    static final class AccessOptions {
        final CheckBox transfer, reset;
        final TextView warning;
        private final boolean save;

        AccessOptions(LinearLayout form, boolean save) {
            this.save = save;
            android.content.Context activity = form.getContext();
            transfer = new CheckBox(activity);
            transfer.setText("Planned migration · transfer controller access");
            transfer.setSaveEnabled(false);
            form.addView(transfer);
            reset = new CheckBox(activity);
            reset.setSaveEnabled(false);
            reset.setText("Sign out all sessions and discard all API tokens");
            warning = new TextView(activity);
            warning.setText("Migration restores access as it was at export. Later revocations are missing. Use a fresh backup. If the password or paired devices changed, cancel and restore with migration off.");
            warning.setVisibility(android.view.View.GONE);
            reset.setVisibility(android.view.View.GONE);
            if (!save) {
                form.addView(warning);
                form.addView(reset);
                transfer.setOnCheckedChangeListener((button, checked) -> {
                    int visibility = checked ? android.view.View.VISIBLE : android.view.View.GONE;
                    warning.setVisibility(visibility);
                    reset.setVisibility(visibility);
                    if (!checked) reset.setChecked(false);
                });
            }
        }

        JSONObject apply(JSONObject settings) throws org.json.JSONException {
            return settings.put("SourceConfirmed", transfer.isChecked())
                    .put("ResetSessionsAndTokens", !save && transfer.isChecked() && reset.isChecked());
        }
    }

    private void addRecoveredRules(LinearLayout form) {
        File[] records = activity.getFilesDir().listFiles((dir, name) ->
            name.matches("recovered-mounts-[0-9]{8}T[0-9]{6}[.][0-9]{9}[.]json"));
        if (records == null || records.length == 0) return;
        java.util.Arrays.sort(records, java.util.Comparator.reverseOrder());
        Button review = new Button(activity);
        review.setText("Review recovered mount-only sources");
        review.setOnClickListener(v -> {
            try {
                File latest = records[0];
                if (!Files.isRegularFile(latest.toPath(), java.nio.file.LinkOption.NOFOLLOW_LINKS)
                        || latest.length() > 65536) throw new IOException();
                JSONArray list = new JSONArray(new String(Files.readAllBytes(latest.toPath()), StandardCharsets.UTF_8));
                StringBuilder message = new StringBuilder("Latest saved list · reconnect these drives manually. The backup did not copy these sources.\n");
                for (int i=0; i<list.length(); i++) {
                    JSONObject item = list.getJSONObject(i);
                    message.append("\n").append(item.getString("Volume")).append(" / ").append(item.getString("Folder"));
                }
                notice(message.toString());
            } catch (Exception e) {
                notice("Unable to read the recovered folder list.");
            }
        });
        form.addView(review);
    }

    void open() {
        if (DroidVeService.isRunning() || busy.get() || pending(activity).exists()) {
            notice("Stop all guests and the DroidVE service before using offline recovery.");
            return;
        }
        boolean save = new File(activity.getFilesDir(), "controller/state.json").isFile();
        if (!save && Prefs.isJoined(activity)) {
            notice("Restore is available on an empty installation only.");
            return;
        }
        LinearLayout form = new LinearLayout(activity);
        form.setOrientation(LinearLayout.VERTICAL);
        int p = (int)(20 * activity.getResources().getDisplayMetrics().density);
        form.setPadding(p, p, p, p);
        EditText password = field(form, save ? "New backup password" : "Password or kit secret");
        EditText repeat = save ? field(form, "Confirm password") : null;
        EditText recipient = save ? field(form, "Recovery Kit public key (age1…)") : null;
        LinkedHashMap<String,EditText> drives=new LinkedHashMap<>(), mountOnly=new LinkedHashMap<>();
        LinearLayout network = new LinearLayout(activity);
        network.setOrientation(LinearLayout.VERTICAL);
        if (save) {
            addRecoveredRules(form);
            form.addView(network);
            Button add = new Button(activity);
            add.setText("Add SMB folder");
            add.setOnClickListener(v -> {
                if (network.getChildCount()<32) new NetworkFolder(network);
                else notice("Choose up to 32 network sources.");
            });
            form.addView(add);
            Button addNfs = new Button(activity);
            addNfs.setText("Add NFS folder");
            addNfs.setOnClickListener(v -> {
                if (network.getChildCount()<32) new NetworkFolder(network, true);
                else notice("Choose up to 32 network sources.");
            });
            form.addView(addNfs);
            Button addDisk = new Button(activity);
            addDisk.setText("Add iSCSI disk");
            addDisk.setOnClickListener(v -> {
                if (network.getChildCount()<32) new BlockSource(network);
                else notice("Choose up to 32 network sources.");
            });
            form.addView(addDisk);
            try {
                JSONObject mounted=DroidVeService.mountedDrives(activity);
                java.util.Iterator<String> names=mounted.keys();
                while(names.hasNext()) {
                    String id=names.next();
                    TextView title=new TextView(activity);
                    title.setText(id+" · DroidVE disk folder");
                    form.addView(title);
                    EditText folders=new EditText(activity);
                    folders.setHint("Blank to exclude, . for all, or one subfolder per line");
                    folders.setMinLines(2);
                    folders.setSaveEnabled(false);
                    form.addView(folders);
                    drives.put(id,folders);
                    TextView label=new TextView(activity);
                    label.setText("Mount only · save paths without their files");
                    form.addView(label);
                    EditText excluded=new EditText(activity);
                    excluded.setHint("Optional exclusions, one relative folder per line");
                    excluded.setSaveEnabled(false);
                    form.addView(excluded);
                    mountOnly.put(id,excluded);
                }
            } catch (Exception e) { notice("Cannot check removable drives."); return; }
        }
        AccessOptions access = new AccessOptions(form, save);
        ScrollView scroll = new ScrollView(activity);
        scroll.addView(form);
        AlertDialog dialog = new AlertDialog.Builder(activity)
            .setTitle(save ? "Back up this server" : "Restore a server")
            .setMessage(save ?
                "Includes local files and credentials. Removable drives are excluded unless selected here. Use a Recovery Kit from the dashboard. Save outside the selected folders and keep the kit separate." :
                "After a loss, leave migration off to reset controller access and disable guest autostart. Rotate application credentials separately. Restore only a trusted archive.")
            .setView(scroll).setNegativeButton("Cancel", null)
            .setPositiveButton("Choose file", null).show();
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v -> {
            String secret = password.getText().toString();
            if (secret.length() < 16 || secret.length() > 256 ||
                    (save && (!secret.equals(repeat.getText().toString()) ||
                    !recipient.getText().toString().trim().matches("age1[a-z0-9]{58}")))) {
                notice("Use a password of 16–256 characters and check the Recovery Kit and confirmation.");
                return;
            }
            try {
                settings = access.apply(new JSONObject().put("Password",secret)
                    .put("Kit", !save && secret.startsWith("AGE-SECRET-KEY-")));
                if (save) {
                    settings.put("Recipient",recipient.getText().toString().trim());
                    JSONArray rules=new JSONArray(), skipped=new JSONArray();
                    for (LinkedHashMap<String,EditText> group:java.util.Arrays.asList(drives,mountOnly)) {
                        for (String id:group.keySet()) {
                            for (String name:group.get(id).getText().toString().split("\n")) {
                                name=name.trim();
                                if (name.isEmpty()) continue;
                                if (name.startsWith("/") || java.util.Arrays.asList(name.split("/")).contains("..") ||
                                        name.length()>240 || rules.length()+skipped.length()>=32) {
                                    settings=null; notice("Choose up to 32 relative folders within the drive."); return;
                                }
                                (group==drives?rules:skipped).put(new JSONObject().put("Volume",id).put("Folder",name));
                            }
                        }
                    }
                    settings.put("Folders",rules).put("MountOnly",skipped);
                    JSONArray shares = new JSONArray(), exports = new JSONArray(), disks = new JSONArray();
                    try {
                        for (int i=0; i<network.getChildCount(); i++) {
                            NetworkSource row = (NetworkSource) network.getChildAt(i);
                            JSONArray list = row instanceof BlockSource ? disks :
                                    ((NetworkFolder)row).nfs ? exports : shares;
                            list.put(row.rule());
                        }
                    } catch (Exception invalid) {
                        settings=null;
                        notice("Check network settings, credentials and disk shutdown confirmation.");
                        return;
                    }
                    settings.put("SMB",shares).put("NFS",exports).put("ISCSI",disks);
                }
                Intent i = new Intent(save ? Intent.ACTION_CREATE_DOCUMENT : Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType(save ? "application/octet-stream" : "*/*");
                if (save) i.putExtra(Intent.EXTRA_TITLE,"DroidVE-server.dve");
                activity.startActivityForResult(i, save ? EXPORT : IMPORT);
                dialog.dismiss();
            } catch (Exception e) { settings = null; notice("Cannot open the system file picker."); }
        });
    }

    private AlertDialog review;
    private static String display(String value) {
        return value.replaceAll("[\\p{Cc}\\p{Cf}\\p{Zl}\\p{Zp}]", " ");
    }

    static String inventoryText(JSONObject inv, boolean transfer, boolean reset) throws Exception {
        if (!"DVE-HOST-1".equals(inv.getString("Format"))) throw new IOException();
        String created = java.time.format.DateTimeFormatter.ofPattern("dd MMM uuuu · HH:mm z",java.util.Locale.ENGLISH)
            .withZone(java.time.ZoneId.systemDefault()).format(java.time.Instant.parse(inv.getString("Created")));
        long bytes = inv.getLong("Bytes");
        String size = bytes < 1024 ? bytes+" bytes" : String.format(java.util.Locale.US,"%.1f %s", bytes >= 1L<<30 ? bytes/1073741824.0 : bytes >= 1L<<20 ? bytes/1048576.0 : bytes/1024.0, bytes >= 1L<<30 ? "GiB" : bytes >= 1L<<20 ? "MiB" : "KiB");
        StringBuilder text = new StringBuilder("DroidVE ").append(display(inv.getString("Version")))
            .append("\n").append(created).append("\n")
            .append(inv.getLong("Files")).append(" files · ").append(size).append(" before compression\n");
        int warningPosition=text.length();
        int issues=0;
        text.append("\nServer access");
        text.append(transfer ? reset ?
                "\nTransfer identity and discard sessions and API tokens." :
                "\nTransfer identity and saved access. Keep the original server offline." :
                "\nReset server access and disable guest autostart. Authorize devices again.");
        text.append("\n");
        JSONObject guests = inv.optJSONObject("Guests");
        if (guests == null) text.append("\nOlder backup · guest list unavailable\n");
        else {
            text.append("\nWorker guests (").append(guests.length()).append(")\n");
            java.util.TreeSet<String> ids = new java.util.TreeSet<>();
            guests.keys().forEachRemaining(ids::add);
            for (String id : ids) {
                JSONObject guest = guests.getJSONObject(id);
                String title = guest.optString("Appliance",guest.optString("Adapter","Guest"));
                switch (title) {
                    case "postgresql": title="PostgreSQL"; break;
                    case "redis": title="Redis"; break;
                    case "immich": title="Immich"; break;
                    case "open-webui": title="Open WebUI"; break;
                    case "llama-cpp": title="llama.cpp"; break;
                    case "gitea": title="Gitea"; break;
                    case "debian": title="Debian"; break;
                }
                text.append(display(title)).append(" · ").append(display(id)).append("\n");
                if (guest.has("CatalogueVersion"))
                    text.append("  Catalogue version ").append(display(guest.getString("CatalogueVersion"))).append("\n");
                String[] labels = {"PostgreSQL","Redis","Model"};
                String[] kinds = {"postgresql","redis","llama-cpp"};
                String[] keys = {"PostgresID","RedisID","ModelID"};
                JSONArray portIssues = inv.has("PortIssues") ? inv.getJSONObject("PortIssues").optJSONArray(id) : null;
                boolean paired = "immich".equals(guest.optString("Appliance")) &&
                    (!guest.optString("PostgresID").isEmpty() || !guest.optString("RedisID").isEmpty());
                for (int i=0; i<keys.length; i++) {
                    String dependency = guest.optString(keys[i]);
                    if (dependency.isEmpty() && !(paired && i<2)) continue;
                    text.append("  ↳ ").append(labels[i]).append(" · ");
                    if (dependency.isEmpty()) {
                        text.append("No instance selected");
                        issues++;
                    } else {
                        text.append(display(dependency));
                        JSONObject target = guests.optJSONObject(dependency);
                        if (target==null) {
                            text.append(" (missing from backup)");
                            issues++;
                        } else if (!kinds[i].equals(target.optString("Appliance"))) {
                            text.append(" (expected ").append(kinds[i]).append(", found ")
                                .append(display(target.optString("Appliance","unknown service"))).append(")");
                            issues++;
                        } else if (portIssues!=null) {
                            for (int j=0; j<portIssues.length(); j++) {
                                if (keys[i].equals(portIssues.getString(j))) {
                                    text.append(" (check saved port)");
                                    issues++;
                                    break;
                                }
                            }
                        }
                    }
                    text.append("\n");
                }
            }
        }
        if (issues>0) text.insert(warningPosition,"\nCheck service connections ("+issues+
            ")\nSome apps may fail to start. Review the links below and reconnect affected services after restore.\n");
        for (String key : new String[]{"Folders","MountOnly"}) {
            JSONArray rules = inv.optJSONArray(key);
            if (rules==null || rules.length()==0) continue;
            text.append(key.equals("Folders") ? "\nCopied to local storage\n" : "\nReferences only · reconnect manually\n");
            for (int i=0; i<rules.length(); i++) {
                JSONObject rule = rules.getJSONObject(i);
                text.append(display(rule.getString("Volume"))).append(" · ")
                    .append(display(rule.getString("Folder"))).append("\n");
            }
        }
        return text.toString();
    }

    void closeReview() {
        if (review != null) review.dismiss();
    }

    static AlertDialog reviewDialog(android.content.Context context, String message,
            java.util.concurrent.CompletableFuture<Boolean> answer, Runnable restoring, Runnable closed) {
        android.text.SpannableString styled = new android.text.SpannableString(message);
        java.util.regex.Matcher headings = java.util.regex.Pattern.compile(
            "(?m)^(Server access|Worker guests .+|Copied to local storage|References only · reconnect manually)$").matcher(message);
        while (headings.find()) {
            styled.setSpan(new android.text.style.StyleSpan(android.graphics.Typeface.BOLD),
                headings.start(),headings.end(),android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
            styled.setSpan(new android.text.style.ForegroundColorSpan(context.getColor(R.color.accent_sky)),
                headings.start(),headings.end(),android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        }
        AlertDialog dialog = new AlertDialog.Builder(context).setTitle("Review server backup")
            .setMessage(styled).setNegativeButton("Cancel",null)
            .setPositiveButton("Restore server",(d,w) -> {
                restoring.run();
                answer.complete(true);
            }).create();
        dialog.setOnDismissListener(d -> {
            closed.run();
            answer.complete(false);
        });
        return dialog;
    }

    private boolean confirmInventory(AlertDialog waiting, String message) throws Exception {
        java.util.concurrent.CompletableFuture<Boolean> answer = new java.util.concurrent.CompletableFuture<>();
        activity.runOnUiThread(() -> {
            if (activity.isFinishing() || activity.isDestroyed()) {
                answer.complete(false);
                return;
            }
            try {
                waiting.hide();
                review = reviewDialog(activity, message, answer, () -> {
                    waiting.setMessage("Restoring server. Keep DroidVE open.");
                    waiting.show();
                }, () -> review=null);
                review.show();
            } catch (RuntimeException e) {
                answer.complete(false);
            }
        });
        return answer.get();
    }

    static JSONObject transferArchive(android.content.Context context, Uri uri, boolean save,
                                JSONObject args, File stage, long budget, LongConsumer progress) throws Exception {
        if (!"content".equals(uri.getScheme())) throw new IOException();
        String binary = context.getApplicationInfo().nativeLibraryDir + "/libdroidve_core.so";
        if (save) {
            args.put("Mounts", DroidVeService.mountedDrives(context));
            try (OutputStream out = context.getContentResolver().openOutputStream(uri, "wt")) {
                if (out == null) throw new IOException();
                ServerArchiveStream.run(binary, context.getDataDir(), args.toString(), budget, null, out, progress);
                return null;
            }
        } else {
            args.put("SparseDisks", true);
            try (InputStream in = context.getContentResolver().openInputStream(uri)) {
                if (in == null) throw new IOException();
                return new JSONObject(ServerArchiveStream.restoreWithInventory(binary, stage, args.toString(), budget, in, progress));
            }
        }
    }

    boolean result(int code,int status,Intent data) {
        if (code!=EXPORT && code!=IMPORT) return false;
        JSONObject args = settings;
        settings = null;
        if (status!=Activity.RESULT_OK || data==null || data.getData()==null) return true;
        if (args==null || DroidVeService.isRunning() || !busy.compareAndSet(false,true)) {
            notice("The server state changed. Start recovery again.");
            return true;
        }
        Uri uri=data.getData();
        AlertDialog waiting = new AlertDialog.Builder(activity).setTitle("Server recovery")
            .setMessage("Checking the archive. Keep DroidVE open.").setCancelable(false).show();
        LongConsumer progress = bytes -> activity.runOnUiThread(() -> {
            if (waiting.isShowing() && !activity.isDestroyed()) {
                String action = code == EXPORT ? "Writing encrypted backup" : "Reading encrypted backup";
                waiting.setMessage(action + " · " + (bytes >> 20) + " MiB transferred. Keep DroidVE open.");
            }
        });
        new Thread(() -> {
            boolean ok=false, insufficient=false, unsupported=false, cancelled=false, changed=false;
            File work=new File(activity.getCacheDir(),"server-"+UUID.randomUUID());
            try {
                if (!work.mkdir()) throw new IOException();
                File stage = new File(work, "host");
                long budget = work.getUsableSpace() - (512L << 20);
                JSONObject inventory = transferArchive(activity, uri, code == EXPORT, args, stage, budget, progress);
                if (DroidVeService.isRunning()) throw new IOException();
                if (code == IMPORT) {
                    boolean transfer=args.getBoolean("SourceConfirmed");
                    String summary=inventoryText(inventory,transfer,args.optBoolean("ResetSessionsAndTokens"));
                    cancelled=!confirmInventory(waiting,summary);
                    if (!cancelled) {
                        if (DroidVeService.isRunning()) throw new IOException();
                        activate(stage,transfer);
                    }
                }
                ok=!cancelled;
            } catch (ServerArchiveStream.SourceChanged e) {
                changed=true;
            } catch (ServerArchiveStream.IncompatibleSettings e) {
                unsupported=true;
            } catch (ServerArchiveStream.InsufficientSpace e) {
                insufficient=true;
            } catch (Exception ignored) {
                // Never include file contents, keys or provider diagnostics in the UI.
            } finally {
                remove(work);
                busy.set(false);
            }
            boolean sourceChanged=changed, success=ok, lowSpace=insufficient, incompatible=unsupported, dismissed=cancelled;
            activity.runOnUiThread(() -> {
                if (activity.isDestroyed()) return;
                waiting.dismiss();
                if (dismissed) return;
                if (success && code==IMPORT) {
                    new AlertDialog.Builder(activity).setTitle("Server restored")
                        .setMessage(args.optBoolean("SourceConfirmed") ?
                            args.optBoolean("ResetSessionsAndTokens") ?
                            "Server identity transferred. All sessions and API tokens were discarded. Keep the old server offline and issue new tokens to trusted clients." :
                            "Access transferred. Keep the old server offline before starting this one." :
                            "Set up a new local administrator and authorize your devices again. Review guest credentials before starting services.")
                        .setCancelable(false).setPositiveButton("Continue", (dialog,which) -> activity.recreate()).show();
                }
                else if (pending(activity).exists()) notice("Server recovery paused. Reopen DroidVE to resume. Services remain stopped.");
                else if (sourceChanged) {
                    if (!activity.isFinishing()) sourceChangedDialog(activity).show();
                }
                else if (incompatible) notice("This backup contains unsupported or invalid settings. Nothing was imported. Try the DroidVE version that created the backup or a compatible newer version.");
                else if (lowSpace) notice("Not enough internal storage to restore this server. Free up space and try again. DroidVE reserves 512 MiB for Android.");
                else notice(success?"Encrypted backup saved. Keep the Recovery Kit separately.":
                    code == IMPORT ?
                    "Restore failed. Check the password or Recovery Kit and make sure the backup is complete. Try another copy if the problem persists." :
                    "Backup failed. Check available space and write access at the destination. Discard the incomplete export.");
            });
        },"server-recovery").start();
        return true;
    }

    // Take the snapshot on the UI thread before a new transfer can start.
    // The durable pending transaction lives separately and must survive.
    static Thread cleanAbandonedWork(android.content.Context context) {
        if (busy.get()) return null;
        File[] work = context.getCacheDir().listFiles((dir,name) ->
            name.matches("(server|completed)-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"));
        if (work == null || work.length == 0) return null;
        Thread cleanup = new Thread(() -> {
            for (File file : work) remove(file);
        }, "recovery-cleanup");
        cleanup.start();
        return cleanup;
    }

    static File pending(android.content.Context ctx) {
        return new File(ctx.getNoBackupFilesDir(), "pending-server-restore");
    }

    boolean resumePending() {
        File stage = pending(activity);
        if (!stage.exists() || !busy.compareAndSet(false,true)) return false;
        try {
            finishRestore(stage, preferences(stage, RestoreTransaction.transfer(stage)));
            notice("Server recovery completed after interruption. Review settings before starting services.");
        } catch (Exception failure) {
            notice("Server recovery is paused. Check internal storage and reopen DroidVE to retry. Services remain stopped.");
        } finally {
            busy.set(false);
        }
        return true;
    }

    private void activate(File stage, boolean transfer) throws Exception {
        if (Prefs.isJoined(activity)) throw new IOException();
        SharedPreferences.Editor prefs = preferences(stage, transfer);
        File transaction = pending(activity);
        RestoreTransaction.prepare(stage, transaction, activity.getFilesDir(), transfer);
        finishRestore(transaction, prefs);
    }

    private SharedPreferences.Editor preferences(File stage, boolean transfer) throws Exception {
        SharedPreferences.Editor prefs=activity.getSharedPreferences("droidve_prefs",0).edit().clear();
        if (transfer) {
            try (InputStream input=new FileInputStream(new File(stage,"shared_prefs/droidve_prefs.xml"))) {
                XmlPullParser xml=Xml.newPullParser();
                xml.setInput(input,"UTF-8");
                for (int type=xml.getEventType();type!=XmlPullParser.END_DOCUMENT;type=xml.next()){
                    if(type!=XmlPullParser.START_TAG) continue;
                    String key=xml.getAttributeValue(null,"name");
                    if (key==null) continue;
                    if ("string".equals(xml.getName())) prefs.putString(key,xml.nextText());
                    else if ("boolean".equals(xml.getName())) prefs.putBoolean(key,Boolean.parseBoolean(xml.getAttributeValue(null,"value")));
                }
            }
        }
        return prefs;
    }

    private void finishRestore(File stage, SharedPreferences.Editor prefs) throws IOException {
        RestoreTransaction.publish(stage, activity.getFilesDir());
        if (!prefs.commit()) throw new IOException();
        File done = new File(activity.getCacheDir(), "completed-" + UUID.randomUUID());
        Files.move(stage.toPath(), done.toPath(), java.nio.file.StandardCopyOption.ATOMIC_MOVE);
        remove(done);
    }
    private static void remove(File file){
        if(!Files.isSymbolicLink(file.toPath()) && file.isDirectory()){
            File[] files=file.listFiles();
            if(files!=null) for(File f:files) remove(f);
        }
        file.delete();
    }
}
