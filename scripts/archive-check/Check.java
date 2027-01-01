package de.droidve.app;
import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.security.*;
import org.json.JSONObject;

public class Check {
 static byte[] hash(File file)throws Exception{
 MessageDigest md=MessageDigest.getInstance("SHA-256");
 try(InputStream in=new FileInputStream(file)){byte[] b=new byte[65536];int n;while((n=in.read(b))!=-1)md.update(b,0,n);}
 return md.digest();
 }
 public static void main(String[] args)throws Exception{
 File dir=new File(args[0]),home=new File(dir,"source"),dest=new File(dir,"restored"),archive=new File(dir,"external.dve");
 String bin=new File(dir,"core").getPath();
 String cfg=new JSONObject().put("Password",UUID.randomUUID().toString()).put("Recipient",args[1]).toString();
 String name="files/agent/instances/vm-test/data/random";
 File data=new File(home,name);data.getParentFile().mkdirs();
 File state=new File(home,"files/controller/state.json");state.getParentFile().mkdirs();Files.write(state.toPath(),"{}".getBytes());
 byte[] chunk=new byte[65536];Random random=new Random(155);
 try(OutputStream out=new FileOutputStream(data)){for(int i=0;i<512;i++){random.nextBytes(chunk);out.write(chunk);}}
 long budget=40L<<20;
 long[] count={0};
 java.util.function.LongConsumer progress=n->{if(n<count[0])throw new AssertionError(); count[0]=n;};
 try(OutputStream out=new FileOutputStream(archive)){ServerArchiveStream.run(bin,home,cfg,budget,null,out,progress);}
 if(count[0]!=archive.length())throw new AssertionError();count[0]=0;
 if(archive.length()<32L<<20)throw new AssertionError();
 System.out.println("32 MiB fixture exported directly through Android streams");
 try(InputStream in=new FileInputStream(archive)){ServerArchiveStream.run(bin,dest,cfg,budget,in,null,progress);}
 if(!Arrays.equals(hash(data),hash(new File(dest,name))))throw new AssertionError();
 if(count[0]!=archive.length())throw new AssertionError();count[0]=0;
 System.out.println("Restored digest and both transfer counters matched");
 File rejected=new File(dir,"rejected");
 for(long limit:new long[]{0,1L<<20}){
 try(InputStream in=new FileInputStream(archive)){
 ServerArchiveStream.run(bin,rejected,cfg,limit,in,null,n->{});throw new AssertionError();
 }catch(ServerArchiveStream.InsufficientSpace expected){}
 if(rejected.exists())throw new AssertionError();
 }
 System.out.println("Low storage identified before transfer and during streaming");
 try(RandomAccessFile f=new RandomAccessFile(archive,"rw")){f.setLength(f.length()-16);}
 try(InputStream in=new FileInputStream(archive)){ServerArchiveStream.run(bin,rejected,cfg,budget,in,null,progress);throw new AssertionError();}catch(ServerArchiveStream.InsufficientSpace wrong){throw new AssertionError(wrong);}catch(IOException expected){}
 if(rejected.exists())throw new AssertionError();
 System.out.println("Truncated input rejected before publication");
 count[0]=0;
 try{ServerArchiveStream.run(bin,home,cfg,budget,null,new OutputStream(){
 public void write(int v)throws IOException{throw new IOException();}
 public void write(byte[] b,int off,int len)throws IOException{throw new IOException();}
 },progress);throw new AssertionError();}catch(IOException expected){}
 if(!Arrays.equals(hash(data),hash(new File(dest,name))))throw new AssertionError();
 System.out.println("Destination interruption handled. Source and restored copy unchanged.");
 checkSparseDisk(dir,bin,cfg);
 File future=new File(dir,"future");
 File policy=new File(future,"files/controller/state.json");
 Files.createDirectories(policy.getParentFile().toPath());
 Files.write(policy.toPath(),"{\"api_tokens\":{\"fixture\":{\"future_scope\":\"read\"}}}".getBytes());
 ByteArrayOutputStream encrypted=new ByteArrayOutputStream();
 ServerArchiveStream.run(bin,future,cfg,budget,null,encrypted,n->{});
 try {
     ServerArchiveStream.run(bin,rejected,cfg,budget,new ByteArrayInputStream(encrypted.toByteArray()),null,n->{});
     throw new AssertionError("unsupported token scope accepted");
 } catch(ServerArchiveStream.IncompatibleSettings expected) {
     if(rejected.exists()) throw new AssertionError("partial restore published");
 }
 System.out.println("Unsupported token scope reported separately. No partial restore.");
 }

 private static void checkSparseDisk(File dir, String binary, String settings) throws Exception {
     File home = new File(dir, "vm-source");
     File state = new File(home, "files/controller/state.json");
     state.getParentFile().mkdirs();
     Files.write(state.toPath(), "{}".getBytes());
     String path = "files/controller/vms/00000000000000ab/disk.raw";
     File disk = new File(home, path);
     disk.getParentFile().mkdirs();
     try (RandomAccessFile file = new RandomAccessFile(disk, "rw")) {
         file.setLength(1L << 30);
         file.writeInt(156);
         file.seek((512L << 20) - 2);
         file.writeLong(156L);
     }
     File archive = new File(dir, "vm.dve");
     File restored = new File(dir, "vm-restored");
     long budget = 4L << 20;
     try (OutputStream out = new FileOutputStream(archive)) {
         ServerArchiveStream.run(binary, home, settings, budget, null, out, n -> {});
     }
     System.out.println("1 GiB sparse VM disk exported. Testing a 4 MiB restore budget.");
     try (InputStream in = new FileInputStream(archive)) {
         ServerArchiveStream.run(binary, restored, settings, budget, in, null, n -> {});
         throw new AssertionError("ordinary budget bypassed");
     } catch (ServerArchiveStream.InsufficientSpace expected) {
         if (restored.exists()) throw new AssertionError("partial restore published");
     }
     String sparse = new JSONObject(settings).put("SparseDisks", true).toString();
     try (InputStream in = new FileInputStream(archive)) {
         ServerArchiveStream.run(binary, restored, sparse, budget, in, null, n -> {});
     }
     File copy = new File(restored, path);
     long allocated = android.system.Os.stat(copy.getPath()).st_blocks * 512L;
     if (allocated > budget || copy.length() != disk.length()
             || !Arrays.equals(hash(disk), hash(copy))) throw new AssertionError("disk mismatch");
     System.out.println("Full SHA-256 matched. Allocated " + allocated / 1024 + " KiB. PASS");
 }
}
