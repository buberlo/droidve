package de.droidve.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.RectF;
import android.net.LocalServerSocket;
import android.net.LocalSocket;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.os.SystemClock;
import android.view.InputDevice;
import android.view.KeyCharacterMap;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.PixelCopy;
import android.view.SurfaceView;
import android.view.View;
import android.widget.TextView;
import android.widget.Toast;
import android.app.Application;
import android.os.Bundle;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/** A single opt-in guest surface, with no display capture or global input privileges. */
public final class GuestScreen {
    public interface Controls {
        String exchange(String text) throws Exception;
        default boolean phoneHelperInstalled() throws Exception {return false;}
        default void setupPhoneHelper() {}
        default void shutdown() {}
        default boolean key(int value,boolean printable){return false;}
        default void displayBounds(RectF bounds){}
        default void releaseKeys(){}
        default void shortcut(int vk){}
        default void pointer(float x,float y,int action){}
        default boolean mouse(float x,float y,int action){return false;}
    }
    private final java.util.concurrent.atomic.AtomicBoolean transferring=new java.util.concurrent.atomic.AtomicBoolean();
    private final Activity host;
    private final View panel;
    private final TextView button;
    private final String id;
    private final Handler ui=new Handler(Looper.getMainLooper());
    private final Controls controls;
    private final ArrayBlockingQueue<byte[]> audio=new ArrayBlockingQueue<>(16);
    private volatile LocalSocket client;
    private volatile WindowsPlayback playback;
    private volatile LocalServerSocket listener;
    private volatile boolean active;
    private long down;
    private volatile long expiresAt;
    private int options;
    private static volatile GuestScreen current;
    // Discovery only. A connection still requires the live, UID-checked socket.
    private static volatile GuestScreen offered;
    static String sharing(String id){
        GuestScreen view=offered;
        if(view==null||!id.equals(view.id)||!view.visible())return "";
        return view.client==null?" shared":" connected";
    }
    private volatile String copied;
    private volatile boolean stopping;

    GuestScreen(Activity host, View panel, TextView button, String guest, Controls controls) {
        this.host=host;
        this.panel=panel;
        this.button=button;
        this.id=guest.equals("Windows 11")?"windows":guest.toLowerCase(java.util.Locale.ROOT);
        this.controls=controls;
        button.setOnClickListener(v->{if(active)stop();else ask();});
        Application.ActivityLifecycleCallbacks lifecycle=new Application.ActivityLifecycleCallbacks(){
            public void onActivityStarted(Activity a){}
            public void onActivityResumed(Activity a){}
            public void onActivityPaused(Activity a){if(a==host&&active)stop();}
            public void onActivityStopped(Activity a){}
            public void onActivityCreated(Activity a,Bundle b){}
            public void onActivitySaveInstanceState(Activity a,Bundle b){}
            public void onActivityDestroyed(Activity a){
                if(a==host){stop();a.getApplication().unregisterActivityLifecycleCallbacks(this);}
            }
        };
        Application app=host.getApplication();
        if(panel.isAttachedToWindow())app.registerActivityLifecycleCallbacks(lifecycle);
        panel.addOnAttachStateChangeListener(new View.OnAttachStateChangeListener(){
            public void onViewAttachedToWindow(View v){app.registerActivityLifecycleCallbacks(lifecycle);}
            public void onViewDetachedFromWindow(View v){
                app.unregisterActivityLifecycleCallbacks(lifecycle);
                stop();
            }
        });
    }

    private void ask(){
        if(!(id.equals("ios")||id.equals("ipados"))||controls==null){ask(false);return;}
        button.setEnabled(false);
        new Thread(()->{
            boolean installed=false;
            try{installed=controls.phoneHelperInstalled();}catch(Exception ignored){}
            boolean ready=installed;
            ui.post(()->{
                button.setEnabled(true);
                if(!host.isFinishing()&&!host.isDestroyed()&&panel.isAttachedToWindow()
                        &&host.hasWindowFocus()&&!active&&!stopping)ask(ready);
            });
        },"guest-helper-check").start();
    }

    private void ask(boolean phoneReady){
        boolean setup=(id.equals("ios")||id.equals("ipados"))&&!phoneReady;
        boolean storage=!id.equals("watchos")&&!id.equals("tvos");
        java.util.List<String> labels=new java.util.ArrayList<>();
        java.util.List<Integer> grants=new java.util.ArrayList<>();
        if(storage){
            labels.add("Files in the guest DroidVE folder");grants.add(1);
            if(!setup){labels.add("Guest clipboard text");grants.add(2);}
        }
        if(!id.equals("windows")&&controls!=null){
            labels.add("Allow shutdown of all Apple guests");grants.add(4);
        }
        labels.add("Limit sharing to one minute");grants.add(0);
        String[] choices=labels.toArray(new String[0]);
        boolean[] selected=new boolean[choices.length];
        AlertDialog.Builder b=new AlertDialog.Builder(host)
            .setTitle("Share guest screen and input with a signed-in administrator?")
            .setNegativeButton("Cancel",null)
            .setPositiveButton("Share",(dialog,which)->{
                if(active||stopping||!panel.isAttachedToWindow()||host.isFinishing()||host.isDestroyed())return;
                options=0;
                for(int i=0;i<selected.length;i++)if(selected[i])options|=grants.get(i);
                copied=null;
                expiresAt=SystemClock.elapsedRealtime()+(selected[selected.length-1]?60000L:1800000L);
                active=true;
                ui.post(countdown);
                button.setTextColor(0xffffb662);
                new Thread(this::serve,"guest-screen").start();

            });
        if(setup&&controls!=null)b.setNeutralButton("Set up clipboard",(d,i)->controls.setupPhoneHelper());
        if(choices.length>0)b.setMultiChoiceItems(choices,selected,(d,i,on)->selected[i]=on);
        AlertDialog dialog=b.show();
        android.widget.Button share=dialog.getButton(AlertDialog.BUTTON_POSITIVE);
        share.setText("Share for 30 minutes");
        dialog.getListView().setOnItemClickListener((parent,view,index,rowId)->{
            selected[index]=dialog.getListView().isItemChecked(index);
            share.setText(selected[selected.length-1]?"Share for 1 minute":"Share for 30 minutes");
        });
    }

    private boolean granted(){
        return active && SystemClock.elapsedRealtime()<expiresAt
            && host.getSystemService(android.os.PowerManager.class).isInteractive()
            && !host.getSystemService(android.app.KeyguardManager.class).isKeyguardLocked();
    }
    private final Runnable countdown=new Runnable(){
        public void run(){
            if(!granted()){stop();return;}
            long seconds=(expiresAt-SystemClock.elapsedRealtime()+999)/1000;
            button.setText(String.format(java.util.Locale.ROOT,"Stop sharing · %d:%02d",seconds/60,seconds%60));
            ui.postDelayed(this,500);
        }
    };
    private static void shutdownPeer(LocalSocket peer){
        try{peer.shutdownOutput();}catch(IOException ignored){}
        try{peer.shutdownInput();}catch(IOException ignored){}
    }

    private void stop(){
        if(active)stopping=true;
        active=false;
        copied=null;
        down=0;
        if(controls!=null)controls.releaseKeys();
        if(offered==this)offered=null;
        if(current==this)current=null;
        ui.removeCallbacks(countdown);
        WindowsPlayback stream=playback;
        playback=null;
        if(stream!=null)stream.close();
        audio.clear();
        LocalServerSocket server=listener;
        if(server!=null){
            // Wake accept even when the grant expires before the first browser arrives.
            try{
                java.io.FileDescriptor fd=server.getFileDescriptor();
                if(fd!=null&&fd.valid())android.system.Os.shutdown(fd,android.system.OsConstants.SHUT_RDWR);
            }
            catch(android.system.ErrnoException ignored){}
            try{server.close();}catch(IOException ignored){}
        }
        // Wake a pending read immediately. A close alone can leave the Mac
        // waiting for its frame timeout after the tablet revokes a grant.
        LocalSocket peer=client;
        if(peer!=null){
            shutdownPeer(peer);
            try{peer.close();}catch(IOException ignored){}
        }
        button.setText("Share");
        button.setTextColor(0xff92d7ff);
    }

    private boolean visible(){
        return granted() && panel.isShown() && host.hasWindowFocus() && !host.isFinishing()
            && !host.isDestroyed() && !host.getSystemService(android.app.KeyguardManager.class).isKeyguardLocked();
    }

    private void serve(){
        try(LocalServerSocket server=new LocalServerSocket("dve-screen-"+Process.myUid()+"-"+id)){
            listener=server;
            if(!active)return;
            offered=this;
            try(LocalSocket socket=server.accept()){
                try{
                    client=socket;
                    if(!granted() || socket.getPeerCredentials().getUid()!=Process.myUid())return;
                    DataOutputStream out=new DataOutputStream(socket.getOutputStream());
                    out.writeByte(options);
                    current=this;
                    if(id.equals("windows")){
                        WindowsPlayback stream=new WindowsPlayback((data)->{
                            if(current==this&&active)enqueue(48000,2,32,data,data.length);
                        });
                        playback=stream;
                        if(active)stream.start();else stream.close();
                    }
                    new Thread(()->read(socket,out),"guest-input").start();
                    while(granted()){
                        long start=SystemClock.elapsedRealtime();
                        byte[] image=capture();
                        if(image==null){audio.clear();SystemClock.sleep(120);continue;}
                        if(!granted())return;
                        send(out,1,image);
                        for(int i=0;i<16;i++){
                            byte[] packet=audio.poll();
                            if(packet==null||!granted())break;
                            send(out,2,packet);
                        }
                        SystemClock.sleep(Math.max(1,90-(SystemClock.elapsedRealtime()-start)));
                    }
                }finally{shutdownPeer(socket);}
            }
        }catch(Exception ignored){
            if(active)ui.post(()->Toast.makeText(host,"Console disconnected",Toast.LENGTH_SHORT).show());
        }finally{
            ui.post(()->{
                stop();
                client=null;
                listener=null;
                stopping=false;
            });
        }
    }

    private static void send(DataOutputStream out,int type,byte[] data)throws IOException{
        synchronized(out){out.writeInt(data.length+1);out.writeByte(type);out.write(data);}
    }

    // The Watch panel includes empty space for the band. Use the same
    // display rectangle for PixelCopy and the inverse input transform.
    private RectF displayBounds(){
        int width=panel.getWidth(),height=panel.getHeight();
        RectF bounds=new RectF(0,0,width,height);
        if(controls!=null)controls.displayBounds(bounds);
        if(!bounds.intersect(0,0,width,height))bounds.set(0,0,width,height);
        return bounds;
    }

    private byte[] capture() throws Exception{
        CountDownLatch done=new CountDownLatch(1);
        Bitmap[] result=new Bitmap[1];
        ui.post(()->{
            if(!visible()||panel.getWidth()==0||panel.getHeight()==0){done.countDown();return;}
            RectF bounds=displayBounds();
            float scale=Math.min(1f,1440f/Math.max(bounds.width(),bounds.height()));
            Bitmap frame=Bitmap.createBitmap(Math.max(1,Math.round(bounds.width()*scale)),
                    Math.max(1,Math.round(bounds.height()*scale)),Bitmap.Config.ARGB_8888);
            try{
                if(panel instanceof SurfaceView){
                    android.graphics.Rect source=new android.graphics.Rect();
                    bounds.roundOut(source);
                    boolean full=source.left==0&&source.top==0&&source.right==panel.getWidth()&&source.bottom==panel.getHeight();
                    PixelCopy.request((SurfaceView)panel,full?null:source,frame,code->{
                        if(code==PixelCopy.SUCCESS&&visible())result[0]=frame;
                        else frame.recycle();
                        done.countDown();
                    },ui);
                }else{
                    Canvas canvas=new Canvas(frame);
                    canvas.scale(scale,scale);
                    canvas.translate(-bounds.left,-bounds.top);
                    panel.draw(canvas);
                    result[0]=frame;
                    done.countDown();
                }
            }catch(RuntimeException ignored){frame.recycle();done.countDown();}
        });
        if(!done.await(2,TimeUnit.SECONDS))throw new IOException();
        Bitmap frame=result[0];
        if(frame==null)return null;
        ByteArrayOutputStream out=new ByteArrayOutputStream();
        try{frame.compress(Bitmap.CompressFormat.JPEG,79,out);return out.toByteArray();}
        finally{frame.recycle();}
    }

    private void read(LocalSocket socket,DataOutputStream out){
        try{
            DataInputStream in=new DataInputStream(socket.getInputStream());
            while(granted()){
                int size=in.readUnsignedShort();
                if(size<1||size>8192)break;
                byte[] packet=new byte[size];
                in.readFully(packet);
                if(!granted())break;
                if(packet[0]==10){
                    if(size==1)ui.post(()->{
                        if(client!=socket||current!=this||!visible()||(options&4)==0||
                                controls==null||id.equals("windows"))return;
                        stop();
                        controls.shutdown();
                    });
                }else if(packet[0]==5 && (options&2)!=0 && controls!=null){
                    if(!transferring.compareAndSet(false,true))continue;
                    new Thread(()->{
                        try{
                            if(!granted()||client!=socket)return;
                            String answer=controls.exchange(new String(packet,1,size-1,StandardCharsets.UTF_8));
                            if(answer==null||answer.isEmpty())throw new IOException();
                            if(granted()&&client==socket)send(out,3,answer.getBytes(StandardCharsets.UTF_8));
                        }catch(Exception failure){
                            try{send(out,4,new byte[]{0});}catch(IOException ignored){}
                        }finally{transferring.set(false);}
                    },"guest-clipboard").start();
                }else ui.post(()->{if(client==socket&&visible())input(ByteBuffer.wrap(packet));});
            }
        }catch(IOException ignored){}finally{ui.post(()->{if(client==socket)stop();});}
    }

    private void input(ByteBuffer data){
        int action=data.get()&255;
        long now=SystemClock.uptimeMillis();
        if(action==6&&data.remaining()==1&&controls!=null){
            int vk=data.get()&255;
            if(vk>='A'&&vk<='Z')controls.shortcut(vk);
        }else if(action>=7&&action<=9&&data.remaining()==4&&controls!=null){
            float nx=(data.getShort()&65535)/65536f;
            float ny=(data.getShort()&65535)/65536f;
            if(!controls.mouse(nx,ny,action))controls.pointer(nx*panel.getWidth(),ny*panel.getHeight(),action);
        }else if(action<=2 && data.remaining()==4){
            float nx=(data.getShort()&65535)/65536f;
            float ny=(data.getShort()&65535)/65536f;
            if(action==0)down=now;
            if(down==0)return;
            if(controls!=null&&controls.mouse(nx,ny,action)){
                if(action==1)down=0;
                return;
            }
            RectF bounds=displayBounds();
            float x=bounds.left+nx*bounds.width();
            float y=bounds.top+ny*bounds.height();
            MotionEvent e=MotionEvent.obtain(down,now,action,x,y,0);
            e.setSource(InputDevice.SOURCE_TOUCHSCREEN);
            try{panel.dispatchTouchEvent(e);}finally{e.recycle();}
            if(action==1)down=0;
        }else if(action==3 && data.remaining()==1){
            int code=data.get()&255;
            // Home and Play/Pause belong exclusively to the guest module.
            if(code==122||code==62){
                if(controls!=null)controls.key(code,false);
                return;
            }
            if(!(code>=19&&code<=23||code==61||code==66||code==67||code==111||code==112))return;
            if(controls!=null&&controls.key(code,false))return;
            host.dispatchKeyEvent(new KeyEvent(KeyEvent.ACTION_DOWN,code));
            host.dispatchKeyEvent(new KeyEvent(KeyEvent.ACTION_UP,code));
        }else if(action==4 && data.remaining()==1){
            int c=data.get()&255;
            if(c<32||c>126)return;
            if(controls!=null&&controls.key(c,true))return;
            KeyEvent[] events=KeyCharacterMap.load(KeyCharacterMap.VIRTUAL_KEYBOARD).getEvents(new char[]{(char)c});
            if(events!=null)for(KeyEvent e:events)host.dispatchKeyEvent(e);
        }
    }

    public static void pcm(int rate,int channels,int bits,byte[] data,int length){
        GuestScreen target=current;
        if(target!=null)target.enqueue(rate,channels,bits,data,length);
    }
    private void enqueue(int rate,int channels,int bits,byte[] data,int length){
        if(!active||length<=0||audio.remainingCapacity()==0)return;
        audio.offer(ByteBuffer.allocate(length+6).putInt(rate).put((byte)channels)
                .put((byte)bits).put(data,0,length).array());
    }
    public static boolean sharing(){return current!=null;}
    public static void guestCopy(String text){
        GuestScreen target=current;
        if(target!=null&&target.granted()&&(target.options&2)!=0)target.copied=text;
    }
    public static String copiedText(){GuestScreen target=current;return target!=null&&target.granted()&&(target.options&2)!=0?target.copied:null;}
}
