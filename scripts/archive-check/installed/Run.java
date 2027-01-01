package de.droidve.restoretest;
import android.app.*;
import android.content.*;
import android.os.*;
import android.hardware.display.*;
import android.media.ImageReader;
import java.io.*;
import java.nio.file.*;
public class Run extends Instrumentation {
 String phase,recipient,port;
 public void onCreate(Bundle b){phase=b.getString("phase");recipient=b.getString("recipient");port=b.getString("port");start();}
 public void onStart(){
  Bundle result=new Bundle();
  try{
   Context c=getTargetContext();
   boolean hand=phase.startsWith("hand");
   File p=ServerRecovery.pending(c);
   if(phase.equals("provider")) ProviderCheck.run(this,recipient,port);
   else if(phase.endsWith("prepare")){
    runOnMainSync(()->{
     try {
      android.widget.LinearLayout parent=new android.widget.LinearLayout(c);
      ServerRecovery.NetworkFolder item=new ServerRecovery.NetworkFolder(parent);
      item.host.setText("192.168.1.40");
      item.share.setText("Fixture");
      item.folder.setText("Photos");
      item.user.setText("demo");
      item.password.setText("temporary");
      if(item.rule().getInt("Port")!=445 || item.rule().getBoolean("MountOnly") ||
          item.password.isSaveEnabled() || !item.rule().getString("Folder").equals("Photos"))throw new AssertionError("SMB inputs");
      item.reference.toggle();
      if(item.password.length()!=0 || item.user.length()!=0 || item.rule().has("Password") ||
          item.rule().has("User") || !item.rule().getBoolean("MountOnly"))throw new AssertionError("SMB mount only");
      ServerRecovery.NetworkFolder nfs=new ServerRecovery.NetworkFolder(parent,true);
      nfs.host.setText("192.168.1.5"); nfs.share.setText("/media"); nfs.folder.setText("Photos");
      nfs.user.setText("1000"); nfs.password.setText("1001");
      if(nfs.rule().getInt("UID")!=1000 || nfs.rule().getInt("GID")!=1001 ||
         nfs.rule().getInt("Port")!=0 || nfs.rule().has("Password"))throw new AssertionError("NFS settings");
      nfs.reference.setChecked(true);
      if(nfs.rule().has("UID") || nfs.rule().has("GID") || !nfs.rule().getBoolean("MountOnly"))
          throw new AssertionError("NFS mount only");
      parent.removeView(nfs);
      ServerRecovery.BlockSource disk=new ServerRecovery.BlockSource(parent);
      disk.host.setText("192.168.1.40"); disk.label.setText("iSCSI-0123456789abcdef0123456789abcdef");
      disk.target.setText("iqn.2026-01.de.droidve:target"); disk.initiator.setText("iqn.2026-01.de.droidve:source");
      try { disk.rule(); throw new AssertionError("missing shutdown"); } catch (IllegalArgumentException expected) {}
      disk.offline.setChecked(true);
      if(disk.rule().getInt("Port")!=3260 || disk.rule().getInt("LUN")!=0) throw new AssertionError("iSCSI defaults");
      disk.user.setText("fixture");
      try { disk.rule(); throw new AssertionError("incomplete CHAP"); } catch (IllegalArgumentException expected) {}
      disk.password.setText("temporary");
      if(!disk.rule().getBoolean("OfflineConfirmed")) throw new AssertionError("iSCSI copy");
      disk.reference.toggle();
      if(disk.rule().has("Password") || disk.rule().has("Initiator") || disk.password.length()!=0 ||
          disk.offline.isChecked()) throw new AssertionError("iSCSI mount only");
      parent.removeView(disk);
      item.reference.toggle();
      try {item.rule();throw new AssertionError("missing login accepted");}catch(IllegalArgumentException expected){}
     }catch(Exception e){throw new RuntimeException(e);}
    });
    File s=new File(c.getCacheDir(),"stage");
    for(String name:new String[]{"files/controller/state.json","files/agent/data","shared_prefs/droidve_prefs.xml"}){
     File f=new File(s,name); f.getParentFile().mkdirs();
     Files.write(f.toPath(),(name.endsWith("xml")?"<map><boolean name='joined' value='true'/><boolean name='auto_start_boot' value='true'/><string name='node_name'>Recovery Lab</string></map>":"{}").getBytes());
    }
    c.getSharedPreferences("droidve_prefs",0).edit().putString("old","discard").commit();
    RestoreTransaction.prepare(s,p,c.getFilesDir(),hand);
    Files.move(new File(p,"files/agent").toPath(),new File(c.getFilesDir(),"agent").toPath());
   } else {
    if(phase.endsWith("resume")){
     runOnMainSync(()->{
      try {
       MainActivity a=(MainActivity)newActivity(MainActivity.class,c,null,(Application)c.getApplicationContext(),new Intent(c,MainActivity.class),c.getPackageManager().getActivityInfo(new ComponentName(c,MainActivity.class),0),"Lab",null,null,null);
       a.finish();
       if(!new ServerRecovery(a).resumePending())throw new AssertionError("resume");
      } catch(Exception e){throw new RuntimeException(e);}
     });
    }
    if (phase.startsWith("provider")) {
        if(p.exists() || Prefs.isJoined(c) || Prefs.isAutoStartBoot(c)) throw new AssertionError("provider recovery");
        ProviderCheck.verify(c.getFilesDir());
    } else {
    if(p.exists()||!new File(c.getFilesDir(),"controller/state.json").isFile()||!new File(c.getFilesDir(),"agent/data").isFile())throw new AssertionError("stage");
    SharedPreferences prefs=c.getSharedPreferences("droidve_prefs",0);
    if(prefs.contains("old")||Prefs.isJoined(c)!=hand||Prefs.isAutoStartBoot(c)!=hand||hand!=Prefs.getNodeName(c).equals("Recovery Lab"))throw new AssertionError("prefs");
    }
   }
   result.putString("result",phase+" PASS");
  }catch(Throwable e){result.putString("result",android.util.Log.getStackTraceString(e));}
  finish(0,result);
 }
}
