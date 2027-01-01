package de.droidve.app;

import java.io.File;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import java.nio.file.StandardCopyOption;

// Publish only a validated stage. The remaining directory entries are the
// durable work list, so an Android process death needs no reverse moves.
final class RestoreTransaction {
    private RestoreTransaction() {}

    static File[] entries(File stage) throws IOException {
        File[] files = new File(stage, "files").listFiles();
        if (files == null) throw new IOException();
        return files;
    }

    private static File target(File root, File entry) throws IOException {
        File dest = new File(root, entry.getName());
        if (!Files.notExists(dest.toPath(), LinkOption.NOFOLLOW_LINKS)) {
            String name = entry.getName();
            if (!(name.equals("apple") || name.equals("windows") || name.equals("home"))
                    || !Files.isDirectory(dest.toPath(), LinkOption.NOFOLLOW_LINKS)
                    || !Files.isDirectory(entry.toPath(), LinkOption.NOFOLLOW_LINKS)) throw new IOException();
            Files.delete(dest.toPath()); // Only empty provider directories.
        }
        return dest;
    }

    static void prepare(File stage, File pending, File root, boolean transfer) throws IOException {
        if (!Files.notExists(pending.toPath(), LinkOption.NOFOLLOW_LINKS)) throw new IOException();
        for (File entry : entries(stage)) target(root, entry);
        Files.createFile(new File(stage, transfer ? "handover" : "loss").toPath());
        Files.move(stage.toPath(), pending.toPath(), StandardCopyOption.ATOMIC_MOVE);
    }

    static boolean transfer(File pending) throws IOException {
        boolean handover = new File(pending, "handover").isFile();
        if (handover == new File(pending, "loss").isFile()) throw new IOException();
        return handover;
    }

    static void publish(File pending, File root) throws IOException {
        for (File entry : entries(pending))
            Files.move(entry.toPath(), target(root, entry).toPath());
        if (!new File(root, "controller/state.json").isFile()) throw new IOException();
    }
}
