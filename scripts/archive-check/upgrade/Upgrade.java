package de.droidve.app;

import android.app.*;
import android.content.*;
import android.os.Bundle;
import android.util.Base64;
import java.io.*;
import java.nio.file.Files;
import org.json.JSONObject;

// Disposable rehearsal packages only. Never link this harness into DroidVE.
public class Upgrade extends Instrumentation {
    private Bundle args;
    public void onCreate(Bundle b) { args=b; start(); }

    private static JSONObject request(javax.net.ssl.SSLSocketFactory tls, String url,
            String token, JSONObject body, int expected) throws Exception {
        javax.net.ssl.HttpsURLConnection conn=(javax.net.ssl.HttpsURLConnection)
            new java.net.URL(url).openConnection(java.net.Proxy.NO_PROXY);
        conn.setSSLSocketFactory(tls);
        if(body!=null) conn.setRequestProperty("Origin","https://"+conn.getURL().getAuthority());
        conn.setConnectTimeout(2000);
        conn.setReadTimeout(8000);
        conn.setInstanceFollowRedirects(false);
        conn.setRequestProperty("Connection","close");
        if(token!=null && token.startsWith("droidve_session=")) conn.setRequestProperty("Cookie",token);
        else if(token!=null) conn.setRequestProperty("Authorization","Bearer "+token);
        try {
            if(body!=null) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type","application/json");
                try(OutputStream out=conn.getOutputStream()) { out.write(body.toString().getBytes("UTF-8")); }
            }
            int status=conn.getResponseCode();
            if(status!=expected) throw new AssertionError("Unexpected HTTP status "+status+" for "+url);
            if(status==401) return null;
            try(BufferedReader in=new BufferedReader(new InputStreamReader(conn.getInputStream(),"UTF-8"))) {
                StringBuilder data=new StringBuilder();
                for(String line;(line=in.readLine())!=null;) data.append(line);
                JSONObject response=new JSONObject(data.toString());
                if(url.endsWith("/auth/login")) {
                    String cookie=conn.getHeaderField("Set-Cookie");
                    if(cookie==null || !cookie.startsWith("droidve_session="+response.getString("token")+";") ||
                            !cookie.contains("; Secure") || !cookie.contains("; HttpOnly"))
                        throw new AssertionError("Missing protected session cookie");
                    response.put("cookie",cookie.split(";",2)[0]);
                }
                return response;
            }
        } finally { conn.disconnect(); }
    }

    // Disposable stopped guests only. The worker's normal scheduler must do the update.
    private void verifyPolicy(String binary, File dir, javax.net.ssl.SSLSocketFactory tls,
            String base, String auth, String password) throws Exception {
        File worker = new File(dir.getParentFile(), "policy-agent");
        String[] ids = {"gitea", "nextcloud"};
        File[] scripts = new File[2];
        byte[] previous = "#!/bin/sh\necho previous\n".getBytes("UTF-8");
        boolean linux="linux".equals(args.getString("phase"));
        if(linux && !worker.mkdir())throw new AssertionError("occupied worker");
        for (int i=0; !linux && i<ids.length; i++) {
            File instance = new File(worker, "instances/vm-"+ids[i]);
            String command = i==0 ? "/opt/gitea/start-gitea.sh" : "/opt/droidve-launch";
            scripts[i] = new File(instance, "rootfs"+command);
            if (!scripts[i].getParentFile().mkdirs() || !new File(instance,"data").mkdirs())
                throw new AssertionError("policy fixture already exists");
            Files.write(scripts[i].toPath(),previous);
            JSONObject spec = new JSONObject().put("id","vm-"+ids[i]).put("name",ids[i])
                .put("appliance",ids[i]).put("adapter","linux-pocketlinux")
                .put("command",new org.json.JSONArray().put(command));
            if (i==1) spec.put("rootfs_sha256",args.getString("cloudDigest"));
            Files.write(new File(instance,"config.json").toPath(),spec.toString().getBytes("UTF-8"));
        }
        if ("dashboard".equals(args.getString("phase"))) {
            for (String id : new String[]{"vm-model","vm-ui"}) {
                boolean client=id.equals("vm-ui");
                File instance=new File(worker,"instances/"+id);
                if (!new File(instance,"rootfs").mkdirs()) throw new AssertionError("existing service");
                JSONObject spec=new JSONObject().put("id",id).put("name",client?"Open WebUI":"Local model")
                    .put("adapter","linux-pocketlinux").put("appliance",client?"open-webui":"llama-cpp")
                    .put("auto_start",client).put("command",new org.json.JSONArray().put("/unused"));
                if (client) spec.put("model_id","vm-model").put("env",new JSONObject().put("DVE_MODEL_PORT","18081"));
                else spec.put("ports",new org.json.JSONArray().put(new JSONObject().put("guest",18081).put("name","http")));
                Files.write(new File(instance,"config.json").toPath(),spec.toString().getBytes("UTF-8"));
            }
        }
        JSONObject ticket=request(tls,base+"cluster/pairing",auth,new JSONObject(),201);
        ProcessBuilder pb=new ProcessBuilder(binary,"agent","--data-dir",worker.getPath(),
            "--controller",base.substring(0,base.indexOf("/api/")),
            "--ca-fingerprint",ticket.getString("fingerprint"),"--node-name","Policy Lab",
            "--heartbeat-interval","2s","--status-addr=","--lan-proxy=false");
        if(linux) {
            pb.environment().put("TMPDIR",worker.getPath());
            pb.environment().put("HOME",worker.getPath());
            String lib=new File(binary).getParent();
            java.util.Collections.addAll(pb.command(),"--runtime-bin",lib+"/libdroidve_runtime.so",
                "--extract-bin",lib+"/libdroidve_extract.so");
        }
        pb.environment().put("DROIDVE_PAIRING_CODE",ticket.getString("code"));
        pb.directory(worker).redirectErrorStream(true).redirectOutput(new File("/dev/null"));
        Process agent=pb.start();
        try {
            String path=null;
            for (int i=0;i<60 && agent.isAlive();i++) {
                org.json.JSONArray nodes=request(tls,base+"cluster/resources",auth,null,200).optJSONArray("nodes");
                if (nodes!=null && nodes.length()==1 && nodes.getJSONObject(0).optBoolean("online")) {
                    path=base+"nodes/"+nodes.getJSONObject(0).getString("id")+"/instances/";
                    break;
                }
                Thread.sleep(500);
            }
            if (path==null) throw new AssertionError("worker unavailable");
            if(linux) {
                try(java.net.ServerSocket done=new java.net.ServerSocket(0,1,java.net.InetAddress.getByName("127.0.0.1"))) {
                    done.setSoTimeout(1800000);
                    Bundle setup=new Bundle();
                    setup.putString("linuxReady",new java.net.URL(base).getPort()+" "+done.getLocalPort()+" "+password+" "+
                        Base64.encodeToString(Files.readAllBytes(new File(dir,"certs/ca.crt").toPath()),Base64.NO_WRAP));
                    sendStatus(2,setup);
                    try(java.net.Socket client=done.accept()){
                        client.setSoTimeout(5000);
                        if(client.getInputStream().read()!=1)throw new AssertionError("client failed");
                    }
                    if(request(tls,path.substring(0,path.length()-1),auth,null,200).optJSONArray("instances")!=null &&
                        request(tls,path.substring(0,path.length()-1),auth,null,200).getJSONArray("instances").length()!=0)
                        throw new AssertionError("guests left");
                }
                return;
            }
            if("dashboard".equals(args.getString("phase"))) {
                int udp;
                try(java.net.DatagramSocket socket=new java.net.DatagramSocket(0)){udp=socket.getLocalPort();}
                byte[] peer=new byte[32];
                new java.security.SecureRandom().nextBytes(peer);
                JSONObject grant=request(tls,base+"wireguard",auth,new JSONObject()
                    .put("peer",Base64.encodeToString(peer,Base64.NO_WRAP)).put("port",udp).put("durationMinutes",1),200);
                if(!grant.getBoolean("active"))throw new AssertionError("dashboard grant");
                new DashboardCheck(this).run(dir,base,auth,password,udp);
                if(request(tls,base+"wireguard",auth,null,200).getBoolean("active"))
                    throw new AssertionError("dashboard grant not revoked");
                return;
            }
            JSONObject kit=request(tls,base+"recovery-kit",auth,new JSONObject(),200);
            for (String id:ids) {
                request(tls,path+"vm-"+id+"/recovery",auth,new JSONObject().put("action","init")
                    .put("password",java.util.UUID.randomUUID().toString()).put("recipient",kit.getString("public")).put("keep",2),200);
            }
            String git=path+"vm-gitea/recovery", cloud=path+"vm-nextcloud/recovery";
            request(tls,git,auth,new JSONObject().put("action","settings").put("auto",true),200);
            boolean ready=false;
            for(int i=0;i<95 && agent.isAlive();i++) {
                JSONObject node=request(tls,base+"cluster/resources",auth,null,200).getJSONArray("nodes").getJSONObject(0);
                org.json.JSONArray guests=node.optJSONArray("instances");
                boolean manual=false, automatic=false;
                for(int j=0;guests!=null && j<guests.length();j++) {
                    JSONObject g=guests.getJSONObject(j);
                    if ("vm-nextcloud".equals(g.getString("id")))
                        manual=!g.optBoolean("auto_update") && "Launcher update available".equals(g.optString("update_notice"));
                    if ("vm-gitea".equals(g.getString("id")))
                        automatic=g.optBoolean("auto_update") && g.optString("update_notice").isEmpty();
                }
                if (manual && automatic) {ready=true;break;}
                Thread.sleep(1000);
            }
            if(!ready) throw new AssertionError("scheduler did not settle");
            byte[] updated=Files.readAllBytes(scripts[0].toPath());
            if(!java.util.Arrays.equals(java.security.MessageDigest.getInstance("SHA-256").digest(updated),
                    Base64.decode(args.getString("gitDigest"),Base64.NO_WRAP)) ||
                    !java.util.Arrays.equals(previous,Files.readAllBytes(scripts[1].toPath())))
                throw new AssertionError("unexpected launcher change");
            JSONObject check=new JSONObject().put("action","check");
            JSONObject applied=request(tls,git,auth,check,200);
            JSONObject pending=request(tls,cloud,auth,check,200);
            if(!applied.getBoolean("Rollback") || applied.getBoolean("Available") ||
                    !pending.getBoolean("Available") || pending.getBoolean("Auto"))
                throw new AssertionError("policy mismatch");
            JSONObject status=new JSONObject().put("action","status");
            org.json.JSONArray cloudPoints=request(tls,cloud,auth,status,200).optJSONArray("points");
            if((cloudPoints!=null && cloudPoints.length()!=0) ||
                    request(tls,git,auth,status,200).getJSONArray("points").length()!=1)
                throw new AssertionError("unexpected recovery points");
            request(tls,git,auth,new JSONObject().put("action","verify").put("kit",true)
                .put("password",kit.getString("secret")).put("at",applied.getString("RestoreAt")),200);
            JSONObject rolled=request(tls,git,auth,new JSONObject().put("action","rollback"),200);
            if(rolled.getBoolean("Rollback") || rolled.getBoolean("Auto") ||
                    !java.util.Arrays.equals(previous,Files.readAllBytes(scripts[0].toPath())))
                throw new AssertionError("rollback failed");
        } finally {
            agent.destroy();
            if(!agent.waitFor(10,java.util.concurrent.TimeUnit.SECONDS)) {
                agent.destroyForcibly();agent.waitFor();
                throw new AssertionError("Agent shutdown timed out");
            }
        }
    }

    // Synthetic grants on unattached views. No real guest, Android display or clipboard.
    private void consoleCheck(android.content.Context c) throws Exception {
        boolean browsers="browsers".equals(args.getString("phase"));
        Class<GuestScreen> type=GuestScreen.class;
        java.lang.reflect.Field active=type.getDeclaredField("active"), expires=type.getDeclaredField("expiresAt"),
            options=type.getDeclaredField("options"), offered=type.getDeclaredField("offered"),
            copied=type.getDeclaredField("copied"), stopping=type.getDeclaredField("stopping");
        java.lang.reflect.Method serve=type.getDeclaredMethod("serve");
        for (java.lang.reflect.AccessibleObject member:new java.lang.reflect.AccessibleObject[]{
                active,expires,options,offered,copied,stopping,serve}) member.setAccessible(true);
        for(String name:new String[]{"iOS","iPadOS","macOS","tvOS","watchOS","Windows 11"}) {
            android.widget.TextView[] button=new android.widget.TextView[1];
            GuestScreen[] screen=new GuestScreen[1];
            runOnMainSync(()->{
                try {
                    Activity a=newActivity(MainActivity.class,c,null,(Application)c.getApplicationContext(),
                        new Intent(c,MainActivity.class),c.getPackageManager().getActivityInfo(new ComponentName(c,MainActivity.class),0),"Lab",null,null,null);
                    button[0]=new android.widget.TextView(c);
                    screen[0]=new GuestScreen(a,new android.view.View(c),button[0],name,null);
                } catch(Exception e){throw new RuntimeException(e);}
            });
            GuestScreen target=screen[0];
            for(int mode=browsers?1:0;mode<3;mode++) {
                if(stopping.getBoolean(target)||active.getBoolean(target))throw new AssertionError("grant not reusable");
                boolean files=browsers && !name.equals("tvOS") && !name.equals("watchOS");
                options.setInt(target,browsers ? (files ? 1 : 0) : (mode==2?2:0));
                expires.setLong(target,android.os.SystemClock.elapsedRealtime()+30000);
                active.setBoolean(target,true);
                Thread server=new Thread(()->{
                    try {serve.invoke(target);} catch(Exception e){throw new RuntimeException(e);}
                });
                server.start();
                for(int i=0;i<200 && offered.get(null)!=target && server.isAlive();i++)Thread.sleep(10);
                if(offered.get(null)!=target)throw new AssertionError("listener missing");
                if(browsers) {
                    String id=name.equals("Windows 11")?"windows":name.toLowerCase(java.util.Locale.ROOT);
                    Bundle ready=new Bundle();
                    ready.putString("panel",id+" "+mode);
                    sendStatus(2,ready);
                    for(int i=0;i<1000 && !GuestScreen.sharing();i++) Thread.sleep(20);
                    if(!GuestScreen.sharing())throw new AssertionError("no browser");
                    Thread.sleep(2500);
                    if(!GuestScreen.sharing())throw new AssertionError("owner lost");
                    Bundle end=new Bundle();
                    end.putString("closing",id);
                    sendStatus(2,end);
                    if(mode==2)expires.setLong(target,android.os.SystemClock.elapsedRealtime()-1);
                    else runOnMainSync(()->button[0].performClick());
                    server.join(1900);
                    runOnMainSync(()->{});
                    if(server.isAlive()||GuestScreen.sharing()||active.getBoolean(target))throw new AssertionError("still shared");
                    Thread.sleep(400);
                    continue;
                }
                try(android.net.LocalSocket peer=new android.net.LocalSocket()) {
                    if(mode!=0) {
                        String id=name.equals("Windows 11")?"windows":name.toLowerCase(java.util.Locale.ROOT);
                        peer.connect(new android.net.LocalSocketAddress("dve-screen-"+android.os.Process.myUid()+"-"+id));
                        peer.setSoTimeout(2000);
                        if(peer.getInputStream().read()!=options.getInt(target))throw new AssertionError("options");
                        for(int i=0;i<100 && !GuestScreen.sharing();i++)Thread.sleep(10);
                        GuestScreen.guestCopy("fixture");
                        if("fixture".equals(GuestScreen.copiedText())!=(mode==2))throw new AssertionError("clipboard grant");
                    }
                    long start=android.os.SystemClock.elapsedRealtime();
                    if(mode==2) {
                        expires.setLong(target,start-1);
                        if(GuestScreen.copiedText()!=null)throw new AssertionError("expired clipboard");
                    } else runOnMainSync(()->button[0].performClick());
                    server.join(1900);
                    runOnMainSync(()->{});
                    if(server.isAlive() || GuestScreen.sharing() || offered.get(null)!=null || copied.get(target)!=null ||
                            stopping.getBoolean(target)||active.getBoolean(target))throw new AssertionError("grant retained "+mode);
                    if(mode!=0 && peer.getInputStream().read()!=-1)throw new AssertionError("peer retained");
                    if(android.os.SystemClock.elapsedRealtime()-start>=2000)throw new AssertionError("slow disconnect");
                }
            }
        }
    }

    private void verifyWorker(String binary, File dir, javax.net.ssl.SSLSocketFactory tls,
            String base, String auth, JSONObject client, String phase) throws Exception {
        File worker = new File(dir.getParentFile(), "agent");
        boolean seed = phase.equals("seed"), loss = phase.equals("loss");
        File identity = new File(worker, "agent_state.json");
        if (identity.exists() == (seed || loss)) throw new AssertionError("unexpected worker identity");
        if (seed) {
            JSONObject guest = new JSONObject().put("id","vm-test").put("name","Recovery guest")
                .put("adapter","linux-pocketlinux").put("command",new org.json.JSONArray().put("/bin/sh"));
            File instance = new File(worker,"instances/vm-test");
            if (!new File(instance,"rootfs").mkdirs()) throw new AssertionError("occupied root");
            Files.write(new File(instance,"config.json").toPath(),guest.toString().getBytes("UTF-8"));
        }
        ProcessBuilder pb = new ProcessBuilder(binary,"agent","--data-dir",worker.getPath(),
            "--controller",base.substring(0,base.indexOf("/api/")),"--node-name","Recovery Lab",
            "--heartbeat-interval","2s","--status-addr=","--lan-proxy=false");
        pb.environment().remove("DROIDVE_PAIRING_CODE");
        if (seed || loss) {
            org.json.JSONArray prior=request(tls,base+"cluster/resources",auth,null,200).optJSONArray("nodes");
            if (prior!=null && prior.length()!=0) throw new AssertionError("unexpected prior worker");
            JSONObject ticket=request(tls,base+"cluster/pairing",auth,new JSONObject(),201);
            pb.command().add("--ca-fingerprint");
            pb.command().add(ticket.getString("fingerprint"));
            pb.environment().put("DROIDVE_PAIRING_CODE",ticket.getString("code"));
        }
        pb.directory(worker).redirectErrorStream(true).redirectOutput(new File("/dev/null"));
        Process agent=pb.start();
        try {
            for(int i=0;i<50 && agent.isAlive();i++) {
                org.json.JSONArray nodes=request(tls,base+"cluster/resources",auth,null,200).optJSONArray("nodes");
                if(nodes!=null && nodes.length()==1) {
                    JSONObject node=nodes.getJSONObject(0);
                    org.json.JSONArray guests=node.optJSONArray("instances");
                    if(node.optBoolean("online") && guests!=null && guests.length()==1 &&
                            "vm-test".equals(guests.getJSONObject(0).getString("id"))) {
                        String id=node.getString("id");
                        if(seed) client.put("workerId",id);
                        if(client.getString("workerId").equals(id)==loss) throw new AssertionError("worker ID mismatch");
                        // A round trip prevents cached heartbeat data from satisfying this check.
                        request(tls,base+"nodes/"+id+"/instances/vm-test/recovery",auth,
                            new JSONObject().put("action","check"),200);
                        return;
                    }
                }
                Thread.sleep(500);
            }
            throw new AssertionError("recovery worker unavailable");
        } finally {
            agent.destroy();
            if(!agent.waitFor(10,java.util.concurrent.TimeUnit.SECONDS)) {
                agent.destroyForcibly(); agent.waitFor();
                throw new AssertionError("recovery worker shutdown timed out");
            }
        }
    }

    private void verifyAccess(String binary, File dir, File guest, String phase) throws Exception {
        boolean seed=phase.equals("seed")||phase.equals("policy")||phase.equals("browsers")||phase.equals("dashboard")||phase.equals("linux"), loss=phase.equals("loss");
        // These random credentials belong exclusively to the disposable test server.
        File fixture=new File(guest,"test-client.json");
        JSONObject client=seed?new JSONObject().put("password",java.util.UUID.randomUUID().toString()):
                new JSONObject(new String(Files.readAllBytes(fixture.toPath()),"UTF-8"));
        int port;
        try(java.net.ServerSocket socket=new java.net.ServerSocket(0,1,java.net.InetAddress.getByName("127.0.0.1"))) {
            port=socket.getLocalPort();
        }
        String host="127.0.0.1:"+port;
        String base="https://"+host+"/api/v1/";
        ProcessBuilder pb=new ProcessBuilder(binary,"controller","--data-dir",dir.getPath(),
                "--listen",host,"--discovery-port","0","--proxy-port-start","0");
        pb.directory(dir).redirectErrorStream(true).redirectOutput(new File("/dev/null"));
        pb.environment().remove("DROIDVE_ADMIN_PASSWORD");
        String replacement=java.util.UUID.randomUUID().toString();
        if(seed||loss) pb.environment().put("DROIDVE_ADMIN_PASSWORD",loss?replacement:client.getString("password"));
        if(phase.equals("browsers"))pb.environment().put("DROIDVE_MODULES",dir.getPath());
        Process server=pb.start();
        try {
            File ca=new File(dir,"certs/ca.crt");
            boolean ready=false;
            for(int i=0;i<150&&server.isAlive();i++) {
                if(ca.isFile()) {
                    try(java.net.Socket probe=new java.net.Socket("127.0.0.1",port)) {ready=true;break;}
                    catch(IOException waiting) {}
                }
                Thread.sleep(100);
            }
            if(!ready) throw new AssertionError("Controller not ready");
            String fingerprint=Base64.encodeToString(java.security.MessageDigest.getInstance("SHA-256")
                    .digest(Files.readAllBytes(ca.toPath())),Base64.NO_WRAP);
            if(seed) client.put("ca",fingerprint);
            if(client.getString("ca").equals(fingerprint)==loss) throw new AssertionError("CA continuity");
            java.security.KeyStore trust=java.security.KeyStore.getInstance(java.security.KeyStore.getDefaultType());
            trust.load(null,null);
            try(InputStream in=new FileInputStream(ca)) {
                trust.setCertificateEntry("lab",java.security.cert.CertificateFactory.getInstance("X.509").generateCertificate(in));
            }
            javax.net.ssl.TrustManagerFactory tm=javax.net.ssl.TrustManagerFactory.getInstance(
                    javax.net.ssl.TrustManagerFactory.getDefaultAlgorithm());
            tm.init(trust);
            javax.net.ssl.SSLContext context=javax.net.ssl.SSLContext.getInstance("TLS");
            context.init(null,tm.getTrustManagers(),null);
            javax.net.ssl.SSLSocketFactory tls=context.getSocketFactory();
            JSONObject login=new JSONObject().put("username","admin").put("password",client.getString("password"));
            JSONObject session=request(tls,base+"auth/login",null,login,loss?401:200);
            if(seed) {
                client.put("session",session.getString("cookie"));
                client.put("api",request(tls,base+"auth/tokens",session.getString("token"),
                    new JSONObject().put("name","lab reader"),201).getString("token"));
                Files.write(fixture.toPath(),client.toString().getBytes("UTF-8"));
            }
            for(String key:new String[]{"session","api"})
                request(tls,base+"cluster/resources",client.getString(key),null,loss||phase.startsWith("reset")?401:200);
            request(tls,base+"cluster/resources","invalid-fixture",null,401);
            if("browsers".equals(phase)) {
                // All exchange paths are inside a new cache directory, never a live guest.
                File lab=dir.getParentFile();
                for(String path:new String[]{"windows/rootfs/Users/user/Downloads","apple/mac/root/Users/darwin/Downloads",
                        "apple/root/private/var/mobile/Containers/Shared/AppGroup/demo/File Provider Storage",
                        "apple/pad/root/private/var/mobile/Containers/Shared/AppGroup/demo/File Provider Storage"}) {
                    File folder=new File(lab,"files/"+path);
                    if(!folder.mkdirs())throw new AssertionError("occupied exchange fixture");
                    if(path.endsWith("File Provider Storage")) {
                        Files.write(new File(folder.getParentFile(),".com.apple.mobile_container_manager.metadata.plist").toPath(),
                            "group.com.apple.FileProvider.LocalStorage".getBytes("UTF-8"));
                    }
                }
                Bundle setup=new Bundle();
                setup.putString("browserSetup",port+" "+client.getString("password"));
                sendStatus(2,setup);
                consoleCheck(getTargetContext());
                return;
            }
            if("policy".equals(phase)||"dashboard".equals(phase)||"linux".equals(phase)) {
                verifyPolicy(binary,dir,tls,base,session.getString("token"),client.getString("password"));
                return;
            }
            if("tunnel".equals(phase)) {
                String peer=args.getString("peer"), local=args.getString("local");
                int udp;
                try(java.net.DatagramSocket socket=new java.net.DatagramSocket(0)){udp=socket.getLocalPort();}
                JSONObject grant=request(tls,base+"wireguard",session.getString("token"),
                    new JSONObject().put("peer",peer).put("subnet",local+"/32").put("port",udp).put("durationMinutes",1),200);
                if(!grant.getBoolean("active")||grant.getInt("dashboardPort")!=port) throw new AssertionError("grant");
                grant.put("ca",Base64.encodeToString(Files.readAllBytes(ca.toPath()),Base64.NO_WRAP));
                Bundle update=new Bundle();
                update.putString("tunnel",Base64.encodeToString(grant.toString().getBytes("UTF-8"),Base64.NO_WRAP));
                sendStatus(1,update);
                long deadline=android.os.SystemClock.elapsedRealtime()+68000;
                while(request(tls,base+"wireguard",session.getString("token"),null,200).getBoolean("active")){
                    if(android.os.SystemClock.elapsedRealtime()>deadline)throw new AssertionError("grant still active");
                    Thread.sleep(500);
                }
                request(tls,base+"cluster/resources",session.getString("token"),null,200);
                Bundle expired=new Bundle();
                expired.putString("expiry","PASS");
                sendStatus(2,expired);
                Thread.sleep(13000);
                request(tls,base+"cluster/resources",session.getString("token"),null,200);
            }
            if(loss) session=request(tls,base+"auth/login",null,login.put("password",replacement),200);
            if(!phase.equals("policy") && !phase.equals("tunnel")) {
                verifyWorker(binary,dir,tls,base,session.getString("token"),client,phase);
                if(seed) Files.write(fixture.toPath(),client.toString().getBytes("UTF-8"));
            }
        } finally {
            server.destroy();
            if(!server.waitFor(10,java.util.concurrent.TimeUnit.SECONDS)) {
                server.destroyForcibly();server.waitFor();
                throw new AssertionError("Controller shutdown timed out");
            }
        }
    }

    public void onStart() {
        Bundle result=new Bundle();
        try {
            Context c=getTargetContext();
            if (!"de.droidve.rehearsal".equals(c.getPackageName())) throw new AssertionError();
            String phase=args.getString("phase");
            String binary=c.getApplicationInfo().nativeLibraryDir+"/libdroidve_core.so";
            String version=c.getPackageManager().getPackageInfo(c.getPackageName(),0).versionName;
            Process proc=new ProcessBuilder(binary,"version").start();
            String core=new BufferedReader(new InputStreamReader(proc.getInputStream())).readLine();
            if (proc.waitFor()!=0 || !("droidve "+version).equals(core)) throw new AssertionError("version");
            if ("console".equals(phase)) {
                consoleCheck(c);
                result.putString("check",phase+" "+version+" PASS");
                finish(0,result);
                return;
            }
            if ("policy".equals(phase)||"browsers".equals(phase)||"dashboard".equals(phase)||"linux".equals(phase)) {
                File lab=Files.createTempDirectory(c.getCacheDir().toPath(),"policy-").toFile();
                File control=new File(lab,"controller");
                if(!control.mkdir()) throw new AssertionError("policy controller");
                if ("linux".equals(phase)) {
                    File images=new File(control,"appliances");
                    if (!ServiceBase.seed(c,images) || ServiceBase.seed(c,images))
                        throw new AssertionError("offline base missing or replaced");
                }
                verifyAccess(binary,control,lab,phase);
                result.putString("check",phase+" "+version+" PASS");
                finish(0,result);
                return;
            }
            boolean loss="loss".equals(phase);
            String settings=new JSONObject().put("Password","disposable test fixture only")
                .put("Recipient",args.getString("recipient")).put("SourceConfirmed",!loss).toString();
            File data=new File(c.getFilesDir(),"agent/instances/vm-test/data/sample");
            File state=new File(c.getFilesDir(),"controller/state.json");
            SharedPreferences prefs=c.getSharedPreferences("droidve_prefs",0);
            byte[] expected=new byte[1048576];
            for(int i=0;i<expected.length;i++) expected[i]=(byte)(i%251);
            if ("seed".equals(phase)) {
                if (data.exists() || state.exists()) throw new AssertionError("occupied");
                data.getParentFile().mkdirs();
                state.getParentFile().mkdirs();
                Files.write(data.toPath(),expected);
                Files.write(state.toPath(),"{\"cluster_name\":\"Lab\",\"api_tokens\":{\"fixture\":{\"name\":\"lab reader\"}},\"pairing_tickets\":{\"old\":{}}}".getBytes());
                if (!prefs.edit().putString("node_name","Recovery Lab").putBoolean("joined",true)
                        .putBoolean("auto_start_boot",false).commit()) throw new AssertionError("commit");
            }
            boolean reset=phase.startsWith("reset");
            if ("reset".equals(phase)) {
                JSONObject options=new JSONObject().put("Password","disposable test fixture only");
                runOnMainSync(()->{
                    try {
                        android.widget.LinearLayout form=new android.widget.LinearLayout(c);
                        ServerRecovery.AccessOptions access=new ServerRecovery.AccessOptions(form,false);
                        if(access.transfer.isChecked() || access.reset.getVisibility()!=android.view.View.GONE)
                            throw new AssertionError("unsafe default");
                        access.transfer.toggle();
                        if(access.warning.getVisibility()!=0 || access.reset.getVisibility()!=0)
                            throw new AssertionError("missing warning");
                        access.reset.toggle();
                        access.transfer.toggle();
                        if(access.reset.isChecked() || access.reset.getVisibility()!=android.view.View.GONE)
                            throw new AssertionError("stale selection");
                        access.transfer.toggle();
                        access.reset.toggle();
                        access.apply(options);
                    } catch(Exception e) { throw new RuntimeException(e); }
                });
                settings=options.toString();
            }
            if ("kit".equals(args.getString("method"))) {
                try (BufferedReader input = new BufferedReader(new InputStreamReader(
                        getContext().getAssets().open("fixture-kit"), "UTF-8"))) {
                    String secret=input.readLine();
                    if (!secret.startsWith("AGE-SECRET-KEY-")) throw new AssertionError("kit fixture");
                    settings=new JSONObject(settings).put("Password",secret).put("Kit",true)
                        .put("Recipient",JSONObject.NULL).toString();
                }
            }
            if (loss || "restore".equals(phase) || "reset".equals(phase)) {
                if (state.exists() || data.exists() || Prefs.isJoined(c)) throw new AssertionError("not fresh");
                File stage=new File(c.getCacheDir(),"import");
                byte[] archive=Base64.decode(args.getString("archive"),Base64.NO_WRAP);
                if ("restore".equals(phase)) {
                    String wrong = "incorrect disposable passphrase";
                    if ("kit".equals(args.getString("method"))) {
                        try (BufferedReader input = new BufferedReader(new InputStreamReader(
                                getContext().getAssets().open("fixture-kit-wrong"), "UTF-8"))) {
                            wrong=input.readLine();
                        }
                        if (!wrong.startsWith("AGE-SECRET-KEY-") || wrong.equals(new JSONObject(settings).getString("Password")))
                            throw new AssertionError("independent kit required");
                    }
                    for (String fault : new String[]{"wrong credential","truncated","damaged","low space"}) {
                        String options=settings;
                        byte[] bytes=archive.clone();
                        long budget=32L<<20;
                        switch (fault) {
                            case "wrong credential": options=new JSONObject(settings).put("Password",wrong).toString(); break;
                            case "truncated": bytes=java.util.Arrays.copyOf(bytes, bytes.length-1); break;
                            case "damaged": bytes[bytes.length-1]^=1; break;
                            case "low space": budget=1024; break;
                        }
                        try {
                            ServerArchiveStream.restoreWithInventory(binary,stage,options,budget,new ByteArrayInputStream(bytes),n->{});
                            throw new AssertionError("accepted "+fault);
                        } catch (ServerArchiveStream.IncompatibleSettings e) {
                            throw new AssertionError("wrong failure class for "+fault);
                        } catch (IOException expectedFailure) {
                            if ((expectedFailure instanceof ServerArchiveStream.InsufficientSpace) != fault.equals("low space"))
                                throw new AssertionError("misclassified "+fault);
                        }
                        String[] leftovers=c.getCacheDir().list((dir,name)->name.startsWith(".restore-host-"));
                        if (stage.exists() || state.exists() || data.exists() || Prefs.isJoined(c)
                                || ServerRecovery.pending(c).exists() || leftovers==null || leftovers.length!=0)
                            throw new AssertionError("partial restore after "+fault);
                    }
                }
                JSONObject inventory=new JSONObject(ServerArchiveStream.restoreWithInventory(binary,stage,settings,
                        32L<<20,new ByteArrayInputStream(archive),n->{}));
                String summary=ServerRecovery.inventoryText(inventory,!loss,reset);
                if (!summary.contains("Worker guests (1)") || !summary.contains("vm-test") ||
                        !summary.contains(loss ? "Reset server access" : reset ? "discard sessions" : "saved access"))
                    throw new AssertionError("wrong restore preview");
                RestoreTransaction.prepare(stage,ServerRecovery.pending(c),c.getFilesDir(),!loss);
                runOnMainSync(()->{
                    try {
                        MainActivity a=(MainActivity)newActivity(MainActivity.class,c,null,(Application)c.getApplicationContext(),
                            new Intent(c,MainActivity.class),c.getPackageManager().getActivityInfo(new ComponentName(c,MainActivity.class),0),"Lab",null,null,null);
                        a.finish();
                        if (!new ServerRecovery(a).resumePending()) throw new AssertionError("resume");
                    } catch(Exception e) { throw new RuntimeException(e); }
                });
            }
            JSONObject saved=new JSONObject(new String(Files.readAllBytes(state.toPath())));
            if (!java.util.Arrays.equals(expected,Files.readAllBytes(data.toPath()))) throw new AssertionError("guest data");
            if (!loss && ((!reset && !"lab reader".equals(saved.getJSONObject("api_tokens").getJSONObject("fixture").getString("name")))
                    || !Prefs.isJoined(c) || Prefs.isAutoStartBoot(c) || !"Recovery Lab".equals(Prefs.getNodeName(c)))) throw new AssertionError("data");
            if ((loss||reset||phase.startsWith("restore")) && saved.optJSONObject("pairing_tickets")!=null &&
                    saved.getJSONObject("pairing_tickets").has("old")) throw new AssertionError("stale ticket");
            if (loss && (Prefs.isJoined(c)||!saved.optString("admin_password_hash","").isEmpty()||saved.optJSONObject("api_tokens")!=null))
                throw new AssertionError("stale grants");
            if (reset && saved.optJSONObject("api_tokens")!=null && saved.getJSONObject("api_tokens").length()!=0)
                throw new AssertionError("old tokens retained");
            verifyAccess(binary,state.getParentFile(),data.getParentFile(),phase);
            if ("export".equals(phase)) {
                ByteArrayOutputStream out=new ByteArrayOutputStream();
                ServerArchiveStream.run(binary,c.getDataDir(),settings,32L<<20,null,out,n->{});
                result.putString("archive",Base64.encodeToString(out.toByteArray(),Base64.NO_WRAP));
            }
            result.putString("check",phase+" "+version+" PASS");
        } catch(Throwable t) { result.putString("error",android.util.Log.getStackTraceString(t)); }
        finish(0,result);
    }
}
