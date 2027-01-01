package de.droidve.app;

import android.content.Context;
import java.io.*;
import java.nio.file.Files;
import java.security.*;

/** Seed the optional offline base once. Never replace a controller-owned image. */
public final class ServiceBase {
    private static final String NAME = "debian13-minimal-arm64.tar.gz";
    private static final String SHA = "d3d136bf4fe67aaa33d876c751dc1f56a062c555031970a1c222db76db19c1b2";

    public static synchronized boolean seed(Context context, File directory) throws IOException {
        File target = new File(directory, NAME);
        if (target.exists()) return false;
        InputStream asset;
        try {
            asset = context.getAssets().open("appliances/" + NAME);
        } catch (FileNotFoundException absent) {
            return false;
        }
        try (InputStream input = asset) {
            Files.createDirectories(directory.toPath());
            File tmp = File.createTempFile("base-", ".part", directory);
            try {
                MessageDigest digest = MessageDigest.getInstance("SHA-256");
                try (FileOutputStream out = new FileOutputStream(tmp)) {
                    byte[] buffer = new byte[65536];
                    for (int n; (n = input.read(buffer)) != -1;) {
                        digest.update(buffer, 0, n);
                        out.write(buffer, 0, n);
                    }
                    out.getFD().sync();
                }
                StringBuilder hex = new StringBuilder();
                for (byte b : digest.digest()) hex.append(String.format("%02x", b & 255));
                if (!SHA.contentEquals(hex)) throw new IOException("Incorrect Debian base digest");
                Files.move(tmp.toPath(), target.toPath());
                return true;
            } catch (NoSuchAlgorithmException e) {
                throw new IOException(e);
            } finally {
                Files.deleteIfExists(tmp.toPath());
            }
        }
    }

    private ServiceBase() {}
}
