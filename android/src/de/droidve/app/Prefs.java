package de.droidve.app;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;

import java.security.SecureRandom;

public final class Prefs {
    public static final String ROLE_WORKER = "worker";
    public static final String ROLE_CONTROLLER_WORKER = "controller_worker";

    private static final String PREF_NAME = "droidve_prefs";
    private static final String KEY_ROLE = "role";
    private static final String KEY_NODE_NAME = "node_name";
    private static final String KEY_CONTROLLER_URL = "controller_url";
    private static final String KEY_PAIRING_CODE = "pairing_code";
    private static final String KEY_PAIRING_TOKEN = "pairing_token";
    private static final String KEY_CA_FINGERPRINT = "ca_fingerprint";
    private static final String KEY_JOINED = "joined";
    private static final String KEY_AUTO_BOOT = "auto_start_boot";
    private static final String KEY_LOCAL_ADMIN_PASS = "local_admin_password";

    private static final String PASS_CHARS = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";

    private Prefs() {}

    private static SharedPreferences sp(Context ctx) {
        return ctx.getApplicationContext().getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE);
    }

    public static String getRole(Context ctx) {
        return sp(ctx).getString(KEY_ROLE, ROLE_WORKER);
    }

    public static void setRole(Context ctx, String role) {
        sp(ctx).edit().putString(KEY_ROLE, role).apply();
    }

    public static boolean isLocalControllerMode(Context ctx) {
        return ROLE_CONTROLLER_WORKER.equals(getRole(ctx));
    }

    public static String getNodeName(Context ctx) {
        String def = (Build.MODEL != null && !Build.MODEL.trim().isEmpty())
                ? Build.MODEL.trim() : "android-node";
        String val = sp(ctx).getString(KEY_NODE_NAME, def);
        return (val == null || val.trim().isEmpty()) ? def : val.trim();
    }

    public static void setNodeName(Context ctx, String name) {
        sp(ctx).edit().putString(KEY_NODE_NAME, name == null ? "" : name.trim()).apply();
    }

    public static String getControllerUrl(Context ctx) {
        return sp(ctx).getString(KEY_CONTROLLER_URL, "");
    }

    public static void setControllerUrl(Context ctx, String url) {
        sp(ctx).edit().putString(KEY_CONTROLLER_URL, url == null ? "" : url.trim()).apply();
    }

    public static String getPairingCode(Context ctx) {
        return sp(ctx).getString(KEY_PAIRING_CODE, "");
    }

    public static void setPairingCode(Context ctx, String code) {
        sp(ctx).edit().putString(KEY_PAIRING_CODE, code == null ? "" : code.trim()).apply();
    }

    public static String getPairingToken(Context ctx) {
        return sp(ctx).getString(KEY_PAIRING_TOKEN, "");
    }

    public static void setPairingToken(Context ctx, String token) {
        sp(ctx).edit().putString(KEY_PAIRING_TOKEN, token == null ? "" : token.trim()).apply();
    }

    public static String getCaFingerprint(Context ctx) {
        return sp(ctx).getString(KEY_CA_FINGERPRINT, "");
    }

    public static void setCaFingerprint(Context ctx, String fp) {
        sp(ctx).edit().putString(KEY_CA_FINGERPRINT, fp == null ? "" : fp.trim()).apply();
    }

    public static boolean isJoined(Context ctx) {
        return sp(ctx).getBoolean(KEY_JOINED, false);
    }

    public static void setJoined(Context ctx, boolean joined) {
        sp(ctx).edit().putBoolean(KEY_JOINED, joined).apply();
    }

    public static boolean isAutoStartBoot(Context ctx) {
        return sp(ctx).getBoolean(KEY_AUTO_BOOT, false);
    }

    public static void setAutoStartBoot(Context ctx, boolean enabled) {
        sp(ctx).edit().putBoolean(KEY_AUTO_BOOT, enabled).apply();
    }

    public static String getOrCreateLocalAdminPassword(Context ctx) {
        String existing = sp(ctx).getString(KEY_LOCAL_ADMIN_PASS, "");
        if (existing != null && !existing.isEmpty()) {
            return existing;
        }
        SecureRandom rng = new SecureRandom();
        StringBuilder sb = new StringBuilder(14);
        for (int i = 0; i < 14; i++) {
            sb.append(PASS_CHARS.charAt(rng.nextInt(PASS_CHARS.length())));
        }
        String pass = sb.toString();
        sp(ctx).edit().putString(KEY_LOCAL_ADMIN_PASS, pass).apply();
        return pass;
    }

    public static void clearClusterMembership(Context ctx) {
        sp(ctx).edit()
                .putBoolean(KEY_JOINED, false)
                .putString(KEY_PAIRING_CODE, "")
                .putString(KEY_PAIRING_TOKEN, "")
                .putString(KEY_CA_FINGERPRINT, "")
                .apply();
    }
}
