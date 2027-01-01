package de.droidve.app;

import android.net.LocalServerSocket;
import android.net.LocalSocket;
import android.os.Process;
import java.io.DataInputStream;
import java.io.IOException;
import java.util.function.Consumer;

/** Accept the mixer's 48 kHz stereo float output only while sharing. */
final class WindowsPlayback extends Thread {
    private final Consumer<byte[]> sink;
    private volatile boolean closed;
    private volatile LocalServerSocket server;
    private volatile LocalSocket peer;

    WindowsPlayback(Consumer<byte[]> sink) {
        super("windows-playback");
        this.sink=sink;
    }

    void close() {
        closed=true;
        // The receiver owns both descriptors. Wake blocked accept/read operations
        // before its try-with-resources releases them on the receiver thread.
        LocalServerSocket listener=server;
        if(listener!=null) {
            try {
                java.io.FileDescriptor fd=listener.getFileDescriptor();
                if(fd!=null && fd.valid())android.system.Os.shutdown(fd,android.system.OsConstants.SHUT_RDWR);
            } catch(android.system.ErrnoException ignored) {}
        }
        LocalSocket socket=peer;
        if(socket!=null) {
            try { socket.shutdownInput(); } catch(IOException ignored) {}
            try { socket.shutdownOutput(); } catch(IOException ignored) {}
        }
    }

    @Override public void run() {
        byte[] chunk=new byte[480*2*Float.BYTES];
        try(LocalServerSocket listener=new LocalServerSocket("dve-audio-"+Process.myUid()+"-windows")) {
            server=listener;
            while(!closed) {
                try(LocalSocket socket=listener.accept()) {
                    peer=socket;
                    if(closed||socket.getPeerCredentials().getUid()!=Process.myUid())continue;
                    DataInputStream input=new DataInputStream(socket.getInputStream());
                    while(!closed) {
                        input.readFully(chunk);
                        if(!closed)sink.accept(chunk);
                    }
                } catch(IOException disconnected) {
                    // The mixer exits after idle periods. Accept its next session.
                } finally {peer=null;}
            }
        } catch(IOException unavailable) {
            // Local audio and the shared screen can continue independently.
        }
    }
}
