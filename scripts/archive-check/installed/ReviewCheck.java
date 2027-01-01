package de.droidve.restoretest;

import android.app.AlertDialog;
import android.app.Instrumentation;
import android.app.Presentation;
import android.content.Context;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.MediaRecorder;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.TextView;
import java.io.File;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

final class ReviewCheck {
    static void run(Instrumentation test, String message) throws Exception {
        record(test,null,1280,960,180,"changed.mp4");
        record(test,null,720,1280,320,"changed-portrait.mp4");
        record(test,message,1280,960,180,"review.mp4");
        record(test,message,720,1280,320,"portrait.mp4");
        org.json.JSONObject guests = new org.json.JSONObject();
        for (String app : new String[]{"Debian","Alpine","Ubuntu","Gitea","code-server","PostgreSQL",
                "Redis","Mosquitto","Node-RED","Home Assistant","AdGuard Home","Pi-hole","WireGuard",
                "Nextcloud","Syncthing","File Browser","Immich","PhotoPrism","Jellyfin","Navidrome",
                "Audiobookshelf","llama.cpp","Open WebUI","Vaultwarden","Uptime Kuma","Grafana"}) {
            guests.put(String.format(java.util.Locale.US,"vm-demo-%02d",guests.length()+1),
                new org.json.JSONObject().put("Appliance",app));
        }
        org.json.JSONObject fixture = new org.json.JSONObject().put("Format","DVE-HOST-1")
            .put("Version","test archive").put("Created","2027-01-01T08:30:00Z")
            .put("Bytes",4294967296L).put("Files",27012).put("Guests",guests);
        record(test,ServerRecovery.inventoryText(fixture,true,true),720,1280,320,"scroll.mp4");
    }

    static void record(Instrumentation test,String message,int width,int height,int density,String file) throws Exception {
        Context c = test.getTargetContext();
        MediaRecorder recorder = new MediaRecorder();
        VirtualDisplay display = null;
        try {
            recorder.setVideoSource(MediaRecorder.VideoSource.SURFACE);
            recorder.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4);
            recorder.setVideoEncoder(MediaRecorder.VideoEncoder.H264);
            recorder.setVideoSize(width,height);
            recorder.setVideoFrameRate(30);
            recorder.setVideoEncodingBitRate(5000000);
            recorder.setOutputFile(new File(c.getCacheDir(),file).getPath());
            recorder.prepare();
            display = c.getSystemService(DisplayManager.class).createVirtualDisplay(
                "DroidVE recovery lab",width,height,density,recorder.getSurface(),
                DisplayManager.VIRTUAL_DISPLAY_FLAG_OWN_CONTENT_ONLY |
                DisplayManager.VIRTUAL_DISPLAY_FLAG_PRESENTATION);
            if (display == null || display.getDisplay().getDisplayId()==0)
                throw new AssertionError("private display unavailable");
            recorder.start();
            if (message==null) checkChange(test,display);
            else for (int action : new int[]{AlertDialog.BUTTON_NEGATIVE,0,AlertDialog.BUTTON_POSITIVE})
                exercise(test,display,message,action);
            recorder.stop();
        } finally {
            if (display!=null) display.release();
            recorder.release();
        }
    }

    private static void checkChange(Instrumentation test, VirtualDisplay display) throws Exception {
        CompletableFuture<Void> closed = new CompletableFuture<>();
        test.runOnMainSync(() -> {
            try {
                Context ctx = new Presentation(test.getTargetContext(),display.getDisplay(),
                    R.style.Theme_DroidVE).getContext();
                AlertDialog dialog = ServerRecovery.sourceChangedDialog(ctx);
                dialog.getWindow().setType(WindowManager.LayoutParams.TYPE_PRIVATE_PRESENTATION);
                dialog.setOnDismissListener(d -> closed.complete(null));
                dialog.show();
                dialog.getWindow().getDecorView().postDelayed(() -> {
                    try {
                        TextView text=dialog.findViewById(android.R.id.message);
                        Button ok=dialog.getButton(AlertDialog.BUTTON_POSITIVE);
                        if (!dialog.isShowing() || text==null || !text.isShown() ||
                            text.getDisplay().getDisplayId()!=display.getDisplay().getDisplayId() ||
                            !text.getText().toString().contains("Discard the incomplete backup") ||
                            !text.getText().toString().contains("Reconnect the original drive"))
                            throw new AssertionError("missing source change instructions");
                        for (TextView view : new TextView[]{text,ok}) {
                            android.graphics.Rect visible = new android.graphics.Rect();
                            if (!view.getGlobalVisibleRect(visible) || visible.height()<view.getHeight() ||
                                visible.width()<view.getWidth() || view.getLineCount()==0)
                                throw new AssertionError("source warning clipped");
                            for (int line=0;line<view.getLineCount();line++)
                                if (view.getLayout().getEllipsisCount(line)!=0)
                                    throw new AssertionError("source warning truncated");
                        }
                        if (!ok.isEnabled() || !"OK".contentEquals(ok.getText()))
                            throw new AssertionError("dismiss unavailable");
                        ok.setPressed(true);
                        ok.postDelayed(() -> { ok.setPressed(false); ok.performClick(); },250);
                    } catch (Throwable failure) { closed.completeExceptionally(failure); dialog.dismiss(); }
                },3200);
            } catch (Throwable failure) { closed.completeExceptionally(failure); }
        });
        closed.get(7,TimeUnit.SECONDS);
        test.waitForIdleSync();
        Thread.sleep(350);
    }

    static void exercise(Instrumentation test, VirtualDisplay display, String message, int action) throws Exception {
        CompletableFuture<Boolean> answer = new CompletableFuture<>();
        AtomicBoolean restoring = new AtomicBoolean(), closed = new AtomicBoolean();
        AlertDialog[] ref = new AlertDialog[1];
        test.runOnMainSync(() -> {
            try {
                Context ctx = new Presentation(test.getTargetContext(),display.getDisplay(),
                    R.style.Theme_DroidVE).getContext();
                AlertDialog dialog = ServerRecovery.reviewDialog(ctx,message,answer,
                    () -> restoring.set(true), () -> closed.set(true));
                dialog.getWindow().setType(WindowManager.LayoutParams.TYPE_PRIVATE_PRESENTATION);
                ref[0]=dialog;
                dialog.show();
            } catch (Throwable failure) { answer.completeExceptionally(failure); }
        });
        if (answer.isCompletedExceptionally()) answer.get();
        Thread.sleep(action==0 ? 500 : 2400);
        test.runOnMainSync(() -> {
            try {
                AlertDialog dialog=ref[0];
                TextView text=dialog.findViewById(android.R.id.message);
                if (!dialog.isShowing() || text==null || !text.isShown() ||
                    !message.contentEquals(text.getText()) || text.getDisplay().getDisplayId()!=display.getDisplay().getDisplayId())
                    throw new AssertionError("review not displayed");
                android.view.ViewParent ancestor=text.getParent();
                while (ancestor!=null && !(ancestor instanceof android.widget.ScrollView)) ancestor=ancestor.getParent();
                boolean longList=message.contains("Worker guests (26)");
                if (longList && !(ancestor instanceof android.widget.ScrollView))
                    throw new AssertionError("no scrolling container");
                if (ancestor instanceof android.widget.ScrollView) {
                    android.widget.ScrollView scroll=(android.widget.ScrollView)ancestor;
                    if (longList && !scroll.canScrollVertically(1)) throw new AssertionError("unscrollable list");
                    if (scroll.canScrollVertically(1)) scroll.fullScroll(android.view.View.FOCUS_DOWN);
                    if (longList && action!=0) scroll.postDelayed(() -> {
                        if (scroll.canScrollVertically(1) || !scroll.canScrollVertically(-1))
                            answer.completeExceptionally(new AssertionError("end not reached"));
                    },850);
                }
                if (action==0) dialog.dismiss();
                else {
                    Button button=dialog.getButton(action);
                    if (!button.isShown() || !button.isEnabled()) throw new AssertionError("button unavailable");
                    if (button.getLayout()==null || button.getLayout().getEllipsisCount(0)!=0 ||
                        button.getWidth()<=0 || button.getHeight()<=0) throw new AssertionError("button clipped");
                    button.postDelayed(() -> button.setPressed(true),1000);
                    button.postDelayed(() -> { button.setPressed(false); button.performClick(); },1250);
                }
            } catch (Throwable failure) { answer.completeExceptionally(failure); }
        });
        boolean accepted=answer.get(5,TimeUnit.SECONDS);
        test.waitForIdleSync();
        Thread.sleep(350);
        if (!closed.get() || accepted!=(action==AlertDialog.BUTTON_POSITIVE) || restoring.get()!=accepted)
            throw new AssertionError("incorrect restore decision");
    }
}
