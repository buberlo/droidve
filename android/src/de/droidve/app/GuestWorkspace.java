package de.droidve.app;

import android.app.Activity;
import android.content.Context;
import android.content.res.Configuration;
import android.content.Intent;
import android.graphics.Typeface;
import android.os.Build;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import org.json.JSONArray;
import org.json.JSONObject;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;

/** Common navigation and content area for private Android guest views. */
public final class GuestWorkspace {
    private static final int MATCH = -1;
    private static final int WRAP = -2;
    private final Activity host;
    private final float scale;

    public static boolean dark(Context base) {
        return new File(base.getCacheDir(),"dark-dashboard").isFile();
    }

    public static Context themed(Context base) {
        Configuration config=new Configuration();
        config.setLocale(java.util.Locale.US);
        config.uiMode=dark(base)?Configuration.UI_MODE_NIGHT_YES:Configuration.UI_MODE_NIGHT_NO;
        return base.createConfigurationContext(config);
    }

    private GuestWorkspace(Activity activity) {
        host = activity;
        scale = activity.getResources().getDisplayMetrics().density;
    }

    private int dp(int value) { return Math.round(value * scale); }

    private TextView label(String name, int color, int size, boolean bold) {
        TextView view = new TextView(host);
        view.setText(name);
        view.setTextColor(color);
        view.setTextSize(size);
        view.setSingleLine();
        view.setEllipsize(TextUtils.TruncateAt.END);
        view.setGravity(Gravity.CENTER_VERTICAL);
        view.setPadding(dp(12),0,dp(12),0);
        view.setMinHeight(dp(40));
        view.setTypeface(Typeface.create("sans-serif",bold ? Typeface.BOLD : Typeface.NORMAL));
        return view;
    }

    public static void home(Activity host) { navigate(host,""); }

    private static void navigate(Activity host, String selection) {
        ExternalDisplay.launchOnDefault(host, new Intent(host, DashboardActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_NO_ANIMATION)
                .putExtra("selection", selection));
        // Windows setup owns its worker until installation has completed.
        if (host.getClass().getName().startsWith("dev.idroid.panel.") && !ExternalDisplay.onSecondary(host))
            host.finish();
    }

    static File inventory(Activity host) { return new File(host.getCacheDir(),"inventory.json"); }

    public static View panel(Activity activity, View content, String guest, String section) {
        return panel(activity,content,guest,section,null,null);
    }

    public static View panel(Activity activity,View content,String guest,String section,
                             View surface,GuestScreen.Controls controls) {
        return new GuestWorkspace(activity).layout(content,guest,section,surface,controls);
    }

    private void statusIcon(TextView item,String status) {
        android.graphics.drawable.GradientDrawable dot=new android.graphics.drawable.GradientDrawable();
        dot.setShape(android.graphics.drawable.GradientDrawable.OVAL);
        dot.setBounds(0,0,dp(9),dp(9));
        dot.setColor("Running".equalsIgnoreCase(status)?0xff16844d:
                ("Installing".equals(status)||"Verifying".equals(status)||"Downloading".equals(status))?0xff087bbd:0xff64748b);
        item.setCompoundDrawables(dot,null,null,null);
        item.setCompoundDrawablePadding(dp(12));
        item.setPadding(dp(18),0,dp(8),0);
    }

    private void followGuest(TextView item,String guest) {
        String prefix=("Windows 11".equals(guest)?"windows":guest.toLowerCase(java.util.Locale.ROOT))+"/";
        ModuleStatus.observe(item,snapshot->{
            String state=snapshot.startsWith(prefix)?snapshot.substring(prefix.length()):"";
            statusIcon(item,state.split(" ",2)[0]);
            int split=state.indexOf(' ');
            item.setText(split>0?guest+"  ·  "+state.substring(split+1)+"%":guest);
            item.setContentDescription(guest+" "+state+(state.contains(" ")?"%":""));
        });
    }

    private View layout(View content,String guest,String section, View surface, GuestScreen.Controls controls) {
        FrameLayout root = new FrameLayout(host);
        root.setBackgroundColor(0xff132238);
        LinearLayout shell = new LinearLayout(host);
        shell.setOrientation(LinearLayout.VERTICAL);
        root.addView(shell,new FrameLayout.LayoutParams(MATCH,MATCH));
        LinearLayout bar = new LinearLayout(host);
        bar.setBackgroundColor(0xff132238);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        shell.addView(bar,MATCH,dp(48));
        TextView logo = label("DroidVE",0xffffffff,17,true);
        logo.setCompoundDrawablesWithIntrinsicBounds(R.drawable.workspace_mark,0,0,0);
        if (logo.getCompoundDrawables()[0]!=null) logo.getCompoundDrawables()[0].setBounds(0,0,dp(22),dp(22));
        logo.setCompoundDrawables(logo.getCompoundDrawables()[0],null,null,null);
        logo.setCompoundDrawablePadding(dp(8));
        logo.setOnClickListener(v->home(host));
        bar.addView(logo,WRAP,MATCH);
        bar.addView(label(guest+"   /   "+section,0xffd5e6f4,14,true),new LinearLayout.LayoutParams(0,MATCH,1));
        boolean wide = host.getResources().getConfiguration().screenWidthDp>=760;
        if(wide) {
            String address=NetworkUtils.getPreferredLanIp();
            if(!"127.0.0.1".equals(address)){
                TextView link=label("https://"+address+":8443",0xffd9ebfa,12,false);
                link.setTypeface(Typeface.MONOSPACE);
                link.setBackgroundColor(0x15ffffff);
                link.setOnClickListener(v->{
                    host.getSystemService(android.content.ClipboardManager.class).setPrimaryClip(
                        android.content.ClipData.newPlainText("DroidVE",link.getText()));
                    android.widget.Toast.makeText(host,"Web address copied",android.widget.Toast.LENGTH_SHORT).show();
                });
                bar.addView(link,WRAP,dp(30));
            }
        }
        TextView dashboard=label("Overview",0xff92d7ff,14,true);
        dashboard.setOnClickListener(v->home(host));
        if(!wide)bar.addView(dashboard,WRAP,MATCH);
        LinearLayout row=new LinearLayout(host);
        shell.addView(row,new LinearLayout.LayoutParams(MATCH,0,1));
        ScrollView rail=new ScrollView(host);
        boolean night=dark(host);
        int ink=night?0xffdeedf9:0xff25465e;
        int selectedText=night?0xffbce6ff:0xff075b91;
        int selectedBg=night?0xff15486b:0xffd8edfb;
        rail.setBackgroundColor(night?0xff132238:0xfff6f9fc);
        LinearLayout items=new LinearLayout(host);
        items.setOrientation(LinearLayout.VERTICAL);
        rail.addView(items);
        if(wide)row.addView(rail,dp(200),MATCH);
        items.addView(label("Inventory",ink,14,true),MATCH,dp(43));
        TextView dc=label("Overview",ink,14,true);
        dc.setOnClickListener(v->home(host));
        items.addView(dc,MATCH,dp(48));
        boolean selected=false;
        try {
            JSONArray entries = new JSONArray(new String(Files.readAllBytes(inventory(host).toPath()),StandardCharsets.UTF_8));
            for(int i=0;i<entries.length();i++) {
                JSONObject entry=entries.getJSONObject(i);
                boolean node=entry.getString("type").equals("node");
                String name=entry.getString("name");
                boolean active=!node&&name.equals(guest)&&entry.getString("type").equals("local");
                selected|=active;
                TextView item=label(name,active?selectedText:ink,13,node||active);
                if(!node)statusIcon(item,entry.optString("status",""));
                else item.setText("▾   "+name);
                if(active){item.setBackgroundColor(selectedBg);followGuest(item,guest);}
                item.setOnClickListener(v->navigate(host,entry.toString()));
                items.addView(item,MATCH,dp(48));
                if(node)items.addView(label("GUESTS",night?0xffafc5da:0xff516879,11,true),MATCH,dp(36));
            }
        } catch(Exception ignored) { }
        if(!selected){
            TextView here=label(guest,selectedText,13,true);
            statusIcon(here,"");
            followGuest(here,guest);
            here.setBackgroundColor(selectedBg);
            items.addView(here,MATCH,dp(48));
        }
        row.addView(content,new LinearLayout.LayoutParams(0,MATCH,1));
        if(surface!=null){
            TextView share=label("Share",0xff92d7ff,14,true);
            bar.addView(share,WRAP,MATCH);
            new GuestScreen(host,surface,share,guest,controls);
        }
        TextView external=label("External",0xff92d7ff,14,true);
        external.setContentDescription("Show on external display");
        external.setVisibility(ExternalDisplay.available(host)?View.VISIBLE:View.GONE);
        bar.addView(external,WRAP,MATCH);
        TextView full=label("⛶",0xffffffff,22,false);
        full.setContentDescription("Full screen");
        bar.addView(full,WRAP,MATCH);
        TextView restore=label("‹ DroidVE",0xffffffff,12,true);
        restore.setBackgroundColor(0xc01b3447);
        restore.setVisibility(View.GONE);
        root.addView(restore,new FrameLayout.LayoutParams(WRAP,dp(36),Gravity.END|Gravity.TOP));
        full.setOnClickListener(v->{bar.setVisibility(View.GONE);rail.setVisibility(View.GONE);restore.setVisibility(View.VISIBLE);});
        restore.setOnClickListener(v->{
            if(ExternalDisplay.onSecondary(host)) ExternalDisplay.returnToTablet(host);
            bar.setVisibility(View.VISIBLE);rail.setVisibility(View.VISIBLE);restore.setVisibility(View.GONE);
        });
        external.setOnClickListener(v->ExternalDisplay.showGuestActivity(host));
        Runnable immersive=()->{
            boolean secondary=ExternalDisplay.onSecondary(host);
            if(secondary){
                bar.setVisibility(View.GONE);rail.setVisibility(View.GONE);restore.setVisibility(View.VISIBLE);
                restore.setText("Show on tablet");
            } else {
                restore.setText("‹ DroidVE");
            }
            external.setVisibility(!secondary && ExternalDisplay.available(host)?View.VISIBLE:View.GONE);
        };
        android.hardware.display.DisplayManager.DisplayListener displays=ExternalDisplay.listen(host, available->immersive.run());
        root.addOnAttachStateChangeListener(new View.OnAttachStateChangeListener(){
            public void onViewAttachedToWindow(View v){immersive.run();}
            public void onViewDetachedFromWindow(View v){ExternalDisplay.unlisten(host, displays);}
        });
        root.post(immersive);
        if(Build.VERSION.SDK_INT>=30)root.setOnApplyWindowInsetsListener((v,in)->{
            android.graphics.Insets safe=in.getInsets(WindowInsets.Type.statusBars()|WindowInsets.Type.displayCutout());
            v.setPadding(safe.left,safe.top,safe.right,in.getInsets(WindowInsets.Type.navigationBars()).bottom);
            return in;
        });
        if(Build.VERSION.SDK_INT>=30)root.post(()->{
            android.view.WindowInsetsController controller=host.getWindow().getInsetsController();
            if(controller!=null)controller.setSystemBarsAppearance(0,
                android.view.WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS |
                android.view.WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS);
        });
        return root;
    }
}
