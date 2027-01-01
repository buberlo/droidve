package de.droidve.restoretest;

import android.app.Instrumentation;
import android.content.*;
import android.net.Uri;
import android.provider.MediaStore;
import android.widget.LinearLayout;
import java.io.*;
import java.nio.file.Files;
import java.util.*;
import org.json.*;

final class ProviderCheck {
    static void run(Instrumentation test, String recipient, String port) throws Exception {
        Context c = test.getTargetContext();
        ContentResolver resolver = c.getContentResolver();
        File state = new File(c.getFilesDir(), "controller/state.json");
        if (!state.getParentFile().mkdirs()) throw new IOException("unexpected server");
        Files.write(state.toPath(), "{}".getBytes());
        for (String id : new String[]{"vm-media","vm-db","vm-cache"}) {
            File config = new File(c.getFilesDir(),"agent/instances/"+id+"/config.json");
            if (!config.getParentFile().mkdirs()) throw new IOException("unexpected instance");
            JSONObject spec = new JSONObject().put("id",id).put("auto_start",true);
            if ("vm-media".equals(id)) spec.put("appliance","immich").put("postgres_id","vm-db").put("redis_id","vm-cache");
            else spec.put("appliance","vm-db".equals(id)?"postgresql":"redis")
                .put("ports",new JSONArray().put(new JSONObject().put("guest","vm-db".equals(id)?5432:6379)));
            if ("vm-media".equals(id)) spec.put("env",new JSONObject().put("DVE_PG_PORT","5433").put("DVE_REDIS_PORT","6379"));
            Files.write(config.toPath(),spec.toString().getBytes("UTF-8"));
        }
        String password = UUID.randomUUID().toString();
        JSONObject save = new JSONObject().put("Password", password).put("Recipient", recipient);
        test.runOnMainSync(() -> {
            try {
                LinearLayout parent = new LinearLayout(c);
                ServerRecovery.NetworkFolder row = new ServerRecovery.NetworkFolder(parent, true);
                row.host.setText("127.0.0.1");
                row.port.setText(port);
                row.share.setText("/");
                row.folder.setText("Photos");
                row.user.setText("1000");
                row.password.setText("1000");
                JSONArray selections = new JSONArray().put(row.rule());
                row.reference.setChecked(true);
                row.folder.setText("Movies");
                save.put("NFS", selections.put(row.rule()));
            } catch (Exception e) { throw new RuntimeException(e); }
        });
        ContentValues values = new ContentValues();
        values.put(MediaStore.MediaColumns.DISPLAY_NAME,"DroidVE-lab-"+UUID.randomUUID()+".dve");
        values.put(MediaStore.MediaColumns.MIME_TYPE,"application/octet-stream");
        values.put(MediaStore.MediaColumns.IS_PENDING,1);
        Uri uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI,values);
        if (uri == null) throw new IOException("insert");
        try {
            checkSourceChange(c,uri,password,recipient);
            File stale = new File(c.getCacheDir(),"stale-port");
            ServerRecovery.transferArchive(c,uri,true,save,stale,32L<<20,n -> {});
            JSONObject staleInventory = ServerRecovery.transferArchive(c,uri,false,
                    new JSONObject().put("Password",password),stale,32L<<20,n -> {});
            String stalePreview = ServerRecovery.inventoryText(staleInventory,false,false);
            if (!stalePreview.contains("Check service connections (1)") ||
                !stalePreview.contains("PostgreSQL · vm-db (check saved port)") ||
                staleInventory.toString().contains("DVE_PG_PORT"))
                throw new AssertionError("incorrect port diagnostics");
            ReviewCheck.record(test,stalePreview,1280,960,180,"ports.mp4");
            File mediaConfig = new File(c.getFilesDir(),"agent/instances/vm-media/config.json");
            JSONObject corrected = new JSONObject(new String(Files.readAllBytes(mediaConfig.toPath()),"UTF-8"));
            corrected.getJSONObject("env").put("DVE_PG_PORT","5432");
            Files.write(mediaConfig.toPath(),corrected.toString().getBytes("UTF-8"));
            File stage = new File(c.getCacheDir(),"provider-restore");
            long[] bytes = {0,0};
            ServerRecovery.transferArchive(c,uri,true,save,stage,32L<<20,n -> bytes[0]=n);
            if (bytes[0] < 1024) throw new IOException("empty export");
            JSONObject load = new JSONObject().put("Password",password);
            JSONObject inventory = ServerRecovery.transferArchive(c,uri,false,load,stage,32L<<20,n -> bytes[1]=n);
            String preview=ServerRecovery.inventoryText(inventory,false,false);
            for (String expected : new String[]{"Worker guests (3)","Immich · vm-media","PostgreSQL · vm-db",
                    "Redis · vm-cache","Copied to local storage"," · Photos","References only"," · Movies",
                    "Reset server access"}) {
                if (!preview.contains(expected)) throw new AssertionError("missing "+expected);
            }
            if (preview.contains(password) || preview.contains(recipient) || preview.contains("missing from backup"))
                throw new AssertionError("unsafe inventory");
            ReviewCheck.run(test,preview);
            if (preview.contains("Check service connections")) throw new AssertionError("valid links flagged");
            JSONObject fixture = new JSONObject(inventory.toString());
            JSONObject guests = fixture.getJSONObject("Guests");
            JSONObject media = guests.getJSONObject("vm-media");
            media.remove("RedisID");
            media.put("PostgresID","vm-cache");
            guests.put("vm-ui",new JSONObject().put("Appliance","open-webui").put("ModelID","vm-db"));
            String mismatch = ServerRecovery.inventoryText(fixture,false,false);
            for (String expected : new String[]{"Check service connections (3)","expected postgresql, found redis",
                    "Redis · No instance selected","expected llama-cpp, found postgresql"})
                if (!mismatch.contains(expected)) throw new AssertionError("missing warning "+expected);
            if (mismatch.indexOf("Check service connections")>mismatch.indexOf("Server access"))
                throw new AssertionError("warning below access policy");
            ReviewCheck.record(test,mismatch,1280,960,180,"dependencies.mp4");
            media.remove("PostgresID");
            guests.getJSONObject("vm-ui").put("ModelID","vm-model");
            guests.put("vm-model",new JSONObject().put("Appliance","llama-cpp"));
            if (ServerRecovery.inventoryText(fixture,false,false).contains("Check service connections"))
                throw new AssertionError("legacy guest or valid model flagged");
            inventory.getJSONObject("Guests").remove("vm-db");
            String missing = ServerRecovery.inventoryText(inventory,true,true);
            if (!missing.contains("vm-db (missing from backup)") || !missing.contains("discard sessions"))
                throw new AssertionError("missing reference warning");
            inventory.remove("Guests");
            if (!ServerRecovery.inventoryText(inventory,true,false).contains("guest list unavailable"))
                throw new AssertionError("legacy inventory");
            if (bytes[0]!=bytes[1]) throw new IOException("transfer length");
            verify(new File(stage,"files"));
            File pending = ServerRecovery.pending(c);
            try {
                RestoreTransaction.prepare(stage,pending,c.getFilesDir(),false);
                throw new AssertionError("existing controller overwritten");
            } catch (IOException expected) {
                if (pending.exists() || !state.isFile()) throw new IOException("collision changed data");
            }
            Files.move(state.getParentFile().toPath(),new File(c.getCacheDir(),"original-controller").toPath());
            Files.move(new File(c.getFilesDir(),"agent").toPath(),new File(c.getCacheDir(),"original-agent").toPath());
            RestoreTransaction.prepare(stage,pending,c.getFilesDir(),false);
            File abandoned = new File(c.getCacheDir(),"server-"+UUID.randomUUID());
            File staged = new File(abandoned,"host/files");
            if (!staged.mkdirs()) throw new IOException("stale stage");
            Files.write(new File(staged,"sample").toPath(),new byte[]{42});
            Files.createSymbolicLink(new File(staged,"link").toPath(),pending.toPath());
            File unrelated = new File(c.getCacheDir(),"server-unrelated");
            if (!unrelated.mkdir()) throw new IOException("control directory");
            ServerRecovery.busy.set(true);
            try {
                if (ServerRecovery.cleanAbandonedWork(c)!=null) throw new AssertionError("active cleanup");
            } finally { ServerRecovery.busy.set(false); }
            Thread cleanup = ServerRecovery.cleanAbandonedWork(c);
            if (cleanup==null) throw new AssertionError("cleanup not scheduled");
            cleanup.join(5000);
            if (cleanup.isAlive() || abandoned.exists() || !unrelated.exists() || !pending.exists())
                throw new AssertionError("cleanup boundaries");
            verify(new File(pending,"files"));

            try {
                ServerRecovery.transferArchive(c,uri,false,new JSONObject().put("Password",UUID.randomUUID().toString()),
                        new File(c.getCacheDir(),"wrong-key"),32L<<20,n -> {});
                throw new AssertionError("wrong password accepted");
            } catch (IOException expected) {}
        } finally {
            if (resolver.delete(uri,null,null)!=1) throw new IOException("cleanup");
        }
    }

    // Supply a disposable mount only to the child process. The Downloads URI
    // and stream are real, but this test does not require removable hardware.
    private static void checkSourceChange(Context c, Uri uri, String password, String recipient) throws Exception {
        File drive = new File(c.getCacheDir(),"usb-fixture");
        File folder = new File(drive,"Photos");
        File sample = new File(folder,"sample");
        if (!folder.mkdirs()) throw new IOException("fixture");
        byte[] data = new byte[4 << 20];
        new java.security.SecureRandom().nextBytes(data);
        Files.write(sample.toPath(),data);
        JSONObject settings = new JSONObject().put("Password",password).put("Recipient",recipient)
                .put("Mounts",new JSONObject().put("USB-test",drive.getAbsolutePath()))
                .put("Folders",new JSONArray().put(new JSONObject().put("Volume","USB-test").put("Folder","Photos")));
        File previous = new File(drive,"original");
        String binary = c.getApplicationInfo().nativeLibraryDir + "/libdroidve_core.so";
        try (OutputStream provider = c.getContentResolver().openOutputStream(uri,"wt")) {
            if (provider==null) throw new IOException("missing provider stream");
            OutputStream interrupt = new FilterOutputStream(provider) {
                int written;
                @Override public void write(byte[] bytes,int off,int len) throws IOException {
                    out.write(bytes,off,len);
                    written+=len;
                    if (written >= 131072 && !previous.exists()) {
                        Files.move(sample.toPath(),previous.toPath());
                        Files.write(sample.toPath(),new byte[data.length]);
                    }
                }
            };
            try {
                ServerArchiveStream.run(binary,c.getDataDir(),settings.toString(),32L<<20,null,interrupt,n -> {});
                throw new AssertionError("source replacement accepted");
            } catch (ServerArchiveStream.SourceChanged expected) {
                if (!previous.exists()) throw new AssertionError("source change not exercised");
            }
        }
        try {
            ServerRecovery.transferArchive(c,uri,false,new JSONObject().put("Password",password),
                    new File(c.getCacheDir(),"partial-restore"),32L<<20,n -> {});
            throw new AssertionError("partial export accepted");
        } catch (IOException expected) {}
    }

    static void verify(File root) throws Exception {
        for (String id : new String[]{"vm-media","vm-db","vm-cache"}) {
            File config = new File(root,"agent/instances/"+id+"/config.json");
            JSONObject spec = new JSONObject(new String(Files.readAllBytes(config.toPath()),"UTF-8"));
            if (!id.equals(spec.getString("id")) || spec.optBoolean("auto_start")) throw new IOException("unsafe guest");
            if ("vm-media".equals(id) && (!"vm-db".equals(spec.getString("postgres_id")) ||
                    !"vm-cache".equals(spec.getString("redis_id")))) throw new IOException("dependency mapping");
        }
        File[] dirs = root.listFiles(f -> f.getName().startsWith("recovered-nfs-"));
        File[] refs = root.listFiles(f -> f.getName().startsWith("recovered-mounts-"));
        if (dirs==null || dirs.length!=1 || refs==null || refs.length!=1)
            throw new IOException("source selections");
        byte[] data = Files.readAllBytes(new File(dirs[0],"Photos/Trip/sample.bin").toPath());
        if (data.length!=2097152) throw new IOException("payload size");
        for (int i=0;i<data.length;i++) if (data[i]!=(byte)(i%251)) throw new IOException("payload mismatch");
        JSONArray list = new JSONArray(new String(Files.readAllBytes(refs[0].toPath()),"UTF-8"));
        if (list.length()!=1 || !"Movies".equals(list.getJSONObject(0).getString("Folder")))
            throw new IOException("missing reference");
        if (!new File(root,"controller/state.json").isFile()) throw new IOException("missing controller");
    }
}
