package de.droidve.app;

import android.content.Context;
import org.json.JSONObject;
import java.io.File;
import java.io.FileInputStream;
import java.io.OutputStream;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import javax.net.ssl.HttpsURLConnection;
import javax.net.ssl.SSLContext;
import javax.net.ssl.TrustManagerFactory;

final class LocalDashboard {
    static final String ORIGIN = "https://127.0.0.1:8443";

    static X509Certificate certificate(Context context, String file) throws Exception {
        File dir = new File(context.getFilesDir(), "controller/certs");
        try (FileInputStream in = new FileInputStream(new File(dir, file))) {
            return (X509Certificate) CertificateFactory.getInstance("X.509").generateCertificate(in);
        }
    }

    static String serverFingerprint(Context context) {
        try {
            X509Certificate leaf = certificate(context, "server.crt");
            leaf.checkValidity();
            byte[] digest = java.security.MessageDigest.getInstance("SHA-256").digest(leaf.getEncoded());
            StringBuilder result = new StringBuilder(95);
            for (byte value : digest) {
                if (result.length() > 0) result.append(':');
                result.append(String.format(java.util.Locale.ROOT, "%02X", value & 255));
            }
            return result.toString();
        } catch (Exception unavailable) {
            return "";
        }
    }

    static HttpsURLConnection connect(Context context, String path) throws Exception {
        KeyStore store = KeyStore.getInstance(KeyStore.getDefaultType());
        store.load(null, null);
        store.setCertificateEntry("cluster", certificate(context, "ca.crt"));
        TrustManagerFactory factory = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());
        factory.init(store);
        SSLContext ssl = SSLContext.getInstance("TLS");
        ssl.init(null, factory.getTrustManagers(), null);
        HttpsURLConnection conn = (HttpsURLConnection) new URL(ORIGIN + path).openConnection();
        conn.setSSLSocketFactory(ssl.getSocketFactory());
        conn.setInstanceFollowRedirects(false);
        conn.setConnectTimeout(1500);
        conn.setReadTimeout(2500);
        return conn;
    }

    static String login(Context context, String password) throws Exception {
        HttpsURLConnection conn = connect(context, "/api/v1/auth/login");
        try {
            conn.setRequestMethod("POST");
            conn.setRequestProperty("Content-Type", "application/json");
            conn.setDoOutput(true);
            JSONObject body = new JSONObject().put("username", "admin").put("password", password);
            try (OutputStream out = conn.getOutputStream()) {
                out.write(body.toString().getBytes(StandardCharsets.UTF_8));
            }
            if (conn.getResponseCode() != 200) throw new java.io.IOException("Controller login failed");
            return new JSONObject(StatusClient.readStream(conn.getInputStream())).getString("token");
        } finally {
            conn.disconnect();
        }
    }
}
