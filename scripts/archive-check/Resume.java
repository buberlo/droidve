package de.droidve.app;

import java.io.*;
import java.nio.file.*;

public class Resume {
    public static void main(String[] args) throws Exception {
        File base = new File(args[0], "resume");
        File root = new File(base,"live"), pending = new File(base,"pending");
        File stage = new File(base,"stage");
        if (args[1].equals("start")) {
            root.mkdirs();
            for (String file : new String[]{"controller/state.json","agent/data","apple/data"}) {
                File f = new File(stage,"files/"+file);
                f.getParentFile().mkdirs();
                Files.write(f.toPath(), file.getBytes());
            }
            RestoreTransaction.prepare(stage,pending,root,true);
            Files.move(new File(pending,"files/agent").toPath(), new File(root,"agent").toPath());
            System.out.println("Stopping process after first directory move");
            Runtime.getRuntime().halt(0);
        }
        if (!RestoreTransaction.transfer(pending)) throw new AssertionError();
        File conflict = new File(root,"apple/data");
        conflict.getParentFile().mkdirs();
        Files.write(conflict.toPath(),new byte[]{42});
        try {
            RestoreTransaction.publish(pending,root);
            throw new AssertionError("overwrote existing data");
        } catch (IOException expected) {}
        if (Files.readAllBytes(conflict.toPath())[0]!=42) throw new AssertionError();
        Files.delete(conflict.toPath());
        RestoreTransaction.publish(pending,root);
        RestoreTransaction.publish(pending,root);
        for (String file : new String[]{"controller/state.json","agent/data","apple/data"}) {
            if (!file.equals(new String(Files.readAllBytes(new File(root,file).toPath())))) throw new AssertionError();
        }
        System.out.println("Resume, conflict preservation and repeated publication passed");
    }
}
