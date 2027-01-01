package de.droidve.app;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

public class PlaybackTest {
    public static void main(String[] args) throws Exception {
        if(args.length==1 && "idle".equals(args[0])) {
            for(boolean connected:new boolean[]{false,true}) {
                AtomicInteger delivered=new AtomicInteger();
                WindowsPlayback receiver=new WindowsPlayback(bytes->delivered.incrementAndGet());
                receiver.start();
                java.lang.reflect.Field field=WindowsPlayback.class.getDeclaredField("server");
                field.setAccessible(true);
                for(int i=0;i<100 && field.get(receiver)==null;i++)Thread.sleep(10);
                if(field.get(receiver)==null)throw new AssertionError("Listener not bound");
                try(android.net.LocalSocket peer=new android.net.LocalSocket()) {
                    if(connected) {
                        peer.connect(new android.net.LocalSocketAddress("dve-audio-"+android.os.Process.myUid()+"-windows"));
                        peer.getOutputStream().write(new byte[24]);
                    }
                    Thread.sleep(150);
                    receiver.close();
                    receiver.join(1500);
                    if(receiver.isAlive()||delivered.get()!=0)
                        throw new AssertionError("Receiver still blocked or partial audio sent, connected="+connected);
                }
                System.out.println("Revoked during "+(connected?"incomplete stereo block":"idle accept"));
            }
            return;
        }
        for(int pass=1;pass<=2;pass++) {
            CountDownLatch received=new CountDownLatch(20);
            AtomicInteger invalid=new AtomicInteger();
            WindowsPlayback playback=new WindowsPlayback(bytes->{
                ByteBuffer b=ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN);
                if(bytes.length!=3840)invalid.incrementAndGet();
                while(b.hasRemaining()){
                    float l=b.getFloat(),r=b.getFloat();
                    if(l!=0.25f||r!=-0.5f)invalid.incrementAndGet();
                }
                received.countDown();
            });
            playback.start();
            if(!received.await(5,TimeUnit.SECONDS))throw new AssertionError("Playback timed out");
            playback.close();
            playback.join(1500);
            if(playback.isAlive()||invalid.get()!=0)throw new AssertionError("Close or stereo mismatch");
            System.out.println("Pass "+pass+" verified 9600 stereo frames and disconnect");
        }
    }
}
