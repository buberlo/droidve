package de.droidve.app;

import android.net.Uri;

public final class JoinUriParser {
    public static final class ParsedJoin {
        public final String url;
        public final String code;
        public final String token;
        public final String fingerprint;

        public ParsedJoin(String url, String code, String token, String fingerprint) {
            this.url = url == null ? "" : url.trim();
            this.code = code == null ? "" : code.trim();
            this.token = token == null ? "" : token.trim();
            this.fingerprint = fingerprint == null ? "" : fingerprint.trim();
        }

        public boolean hasAnyData() {
            return !url.isEmpty() || !code.isEmpty() || !fingerprint.isEmpty();
        }
    }

    private JoinUriParser() {}

    public static ParsedJoin parse(String raw) {
        if (raw == null) {
            return null;
        }
        String trimmed = raw.trim();
        if (trimmed.isEmpty()) {
            return null;
        }
        if (trimmed.startsWith("droidve://")) {
            Uri uri = Uri.parse(trimmed);
            String url = uri.getQueryParameter("url");
            String code = uri.getQueryParameter("code");
            String token = uri.getQueryParameter("token");
            String fp = uri.getQueryParameter("fp");
            ParsedJoin parsed = new ParsedJoin(url, code, token, fp);
            return parsed.hasAnyData() ? parsed : null;
        }
        if (trimmed.startsWith("https://") || trimmed.startsWith("http://")) {
            return new ParsedJoin(trimmed, "", "", "");
        }
        return null;
    }

    public static String shortFingerprint(String fp) {
        if (fp == null) {
            return "";
        }
        String clean = fp.replace(":", "").trim().toUpperCase();
        if (clean.length() <= 16) {
            return clean;
        }
        return clean.substring(0, 8) + "..." + clean.substring(clean.length() - 8);
    }
}
