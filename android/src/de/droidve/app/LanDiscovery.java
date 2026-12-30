package de.droidve.app;

import android.content.Context;
import android.net.wifi.WifiManager;

import org.json.JSONObject;

import java.net.DatagramPacket;
import java.net.DatagramSocket;
import java.net.InetAddress;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public final class LanDiscovery {
    public static final int DISCOVERY_PORT = 48443;
    public static final String DISCOVER_MAGIC = "DROIDVE_DISCOVER";

    public static final class DiscoveredController {
        public final String clusterName;
        public final String controllerUrl;
        public final String fingerprint;
        public final String version;

        public DiscoveredController(String clusterName, String controllerUrl, String fingerprint, String version) {
            this.clusterName = clusterName;
            this.controllerUrl = controllerUrl;
            this.fingerprint = fingerprint;
            this.version = version;
        }
    }

    private LanDiscovery() {}

    public static List<DiscoveredController> discover(Context ctx, int timeoutMs) {
        Map<String, DiscoveredController> found = new LinkedHashMap<>();
        WifiManager.MulticastLock lock = null;
        DatagramSocket socket = null;
        try {
            WifiManager wifi = (WifiManager) ctx.getApplicationContext().getSystemService(Context.WIFI_SERVICE);
            if (wifi != null) {
                lock = wifi.createMulticastLock("droidve_lan_discovery");
                lock.setReferenceCounted(false);
                lock.acquire();
            }

            socket = new DatagramSocket();
            socket.setBroadcast(true);
            socket.setSoTimeout(400);

            byte[] payload = DISCOVER_MAGIC.getBytes(StandardCharsets.UTF_8);
            List<InetAddress> targets = NetworkUtils.getBroadcastAddresses();
            for (InetAddress target : targets) {
                try {
                    DatagramPacket pkt = new DatagramPacket(payload, payload.length, target, DISCOVERY_PORT);
                    socket.send(pkt);
                } catch (Exception ignored) {
                }
            }

            long deadline = System.currentTimeMillis() + Math.max(500, timeoutMs);
            byte[] buf = new byte[4096];
            while (System.currentTimeMillis() < deadline) {
                DatagramPacket resp = new DatagramPacket(buf, buf.length);
                try {
                    socket.receive(resp);
                    String body = new String(resp.getData(), resp.getOffset(), resp.getLength(), StandardCharsets.UTF_8).trim();
                    JSONObject obj = new JSONObject(body);
                    String url = obj.optString("controller_url", "").trim();
                    if (!url.isEmpty() && !found.containsKey(url)) {
                        String cluster = obj.optString("cluster_name", "DroidVE Cluster");
                        String fp = obj.optString("fingerprint", "");
                        String ver = obj.optString("version", "");
                        found.put(url, new DiscoveredController(cluster, url, fp, ver));
                    }
                } catch (SocketTimeoutException ignored) {
                } catch (Exception ignored) {
                }
            }
        } catch (Exception ignored) {
        } finally {
            if (socket != null) {
                try {
                    socket.close();
                } catch (Exception ignored) {
                }
            }
            if (lock != null && lock.isHeld()) {
                try {
                    lock.release();
                } catch (Exception ignored) {
                }
            }
        }
        return new ArrayList<>(found.values());
    }
}
