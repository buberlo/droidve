package de.droidve.app;

import android.content.Context;
import android.os.Handler;
import android.os.Looper;
import java.io.File;
import java.nio.file.Files;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.Executors;
import java.util.concurrent.Executor;
import java.util.function.Supplier;

/** Each module has a private process. A stale report expires at the controller. */
public final class ModuleStatus {
    private static final Handler ui=new Handler(Looper.getMainLooper());
    private static final Executor io=Executors.newSingleThreadExecutor();
    private static Runnable tick;
    private static String last;
    // Each engine has its own process. Keep only attached views subscribed.
    private static final java.util.Set<java.util.function.Consumer<String>> observers=new java.util.HashSet<>();
    static void observe(android.view.View view,java.util.function.Consumer<String> observer) {
        view.addOnAttachStateChangeListener(new android.view.View.OnAttachStateChangeListener(){
            public void onViewAttachedToWindow(android.view.View v){ observers.add(observer); }
            public void onViewDetachedFromWindow(android.view.View v){ observers.remove(observer); }
        });
    }
    // Called on the UI thread after shutdown. Drain any queued heartbeat before
    // notifying the activity that it can finish and terminate its process.
    public static void stopped(Context context, String id, Runnable finished) {
        if(tick!=null)ui.removeCallbacks(tick);
        tick=null;
        File base=context.getFilesDir();
        io.execute(()->{
            try {
                Files.deleteIfExists(new File(base,"module-"+id).toPath());
                if(id.equals(last))last=null;
            }catch(java.io.IOException ignored){
                // The controller also expires orphaned reports.
            }finally{ui.post(finished);}
        });
    }
    public static void follow(Context context,Supplier<String> source) {
        if(tick!=null)ui.removeCallbacks(tick);
        File base=context.getFilesDir();
        tick=new Runnable(){
            @Override public void run(){
                String snapshot=source.get();
                for(java.util.function.Consumer<String> observer:observers)observer.accept(snapshot);
                String report=snapshot.endsWith("/Running")
                        ?snapshot+GuestScreen.sharing(snapshot.substring(0,snapshot.indexOf('/'))):snapshot;
                io.execute(()->{
                    try {
                        int sep=snapshot.indexOf('/');
                        String id=sep<0?null:snapshot.substring(0,sep);
                        if(last!=null&&!last.equals(id))Files.deleteIfExists(new File(base,"module-"+last).toPath());
                        last=id;
                        if(id!=null){
                            File next=new File(base,"module-"+id+".tmp");
                            Files.write(next.toPath(),report.substring(sep+1).getBytes(StandardCharsets.UTF_8));
                            Files.move(next.toPath(),new File(base,"module-"+id).toPath(),
                                    java.nio.file.StandardCopyOption.ATOMIC_MOVE);
                        }
                    }catch(java.io.IOException ignored){}
                });
                ui.postDelayed(this,5000);
            }
        };
        ui.post(tick);
    }
}
