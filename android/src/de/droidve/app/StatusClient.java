package de.droidve.app;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

public final class StatusClient {
    public static final String STATUS_URL = "http://127.0.0.1:48444/status";
    public static final String EMERGENCY_STOP_URL = "http://127.0.0.1:48444/emergency-stop";

    public static final class GuestStatus {
        public final String id;
        public final String name;
        public final String status;
        public final String adapter;
        public final int ramMb;
        public final String portsSummary;

        public GuestStatus(String id, String name, String status, String adapter, int ramMb, String portsSummary) {
            this.id = id;
            this.name = name;
            this.status = status;
            this.adapter = adapter;
            this.ramMb = ramMb;
            this.portsSummary = portsSummary;
        }
    }

    public static final class NodeStatus {
        public boolean reachable;
        public boolean connected;
        public boolean approved;
        public String nodeId = "";
        public String nodeName = "";
        public String controllerUrl = "";
        public String lastError = "";
        public int ramTotalMb;
        public int ramUsedMb;
        public int diskFreeMb;
        public int batteryPct = -1;
        public boolean charging;
        public double tempC;
        public final List<GuestStatus> instances = new ArrayList<>();

        public int runningGuestCount() {
            int c = 0;
            for (GuestStatus g : instances) {
                if ("RUNNING".equalsIgnoreCase(g.status)) {
                    c++;
                }
            }
            return c;
        }
    }

    private StatusClient() {}

    public static NodeStatus fetch() {
        NodeStatus out = new NodeStatus();
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(STATUS_URL).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(1500);
            conn.setReadTimeout(1500);
            int code = conn.getResponseCode();
            if (code != 200) {
                return out;
            }
            String body = readStream(conn.getInputStream());
            JSONObject root = new JSONObject(body);
            out.reachable = true;
            out.connected = root.optBoolean("connected", false);
            out.approved = root.optBoolean("approved", false);
            out.nodeId = root.optString("node_id", "");
            out.nodeName = root.optString("node_name", "");
            out.controllerUrl = root.optString("controller_url", "");
            out.lastError = root.optString("last_error", "");

            JSONObject metrics = root.optJSONObject("metrics");
            if (metrics != null) {
                out.ramTotalMb = metrics.optInt("ram_total_mb", 0);
                out.ramUsedMb = metrics.optInt("ram_used_mb", 0);
                out.diskFreeMb = metrics.optInt("disk_free_mb", 0);
                out.batteryPct = metrics.optInt("battery_pct", -1);
                out.charging = metrics.optBoolean("charging", false);
                out.tempC = metrics.optDouble("temp_c", 0.0);
            }

            JSONArray arr = root.optJSONArray("instances");
            if (arr != null) {
                for (int i = 0; i < arr.length(); i++) {
                    JSONObject item = arr.optJSONObject(i);
                    if (item == null) {
                        continue;
                    }
                    String portsSummary = formatPorts(item.optJSONArray("ports"));
                    out.instances.add(new GuestStatus(
                            item.optString("id", ""),
                            item.optString("name", item.optString("id", "guest")),
                            item.optString("status", "UNKNOWN"),
                            item.optString("adapter", ""),
                            item.optInt("ram_mb", 0),
                            portsSummary
                    ));
                }
            }
        } catch (Exception ignored) {
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
        return out;
    }

    public static boolean postEmergencyStop() {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(EMERGENCY_STOP_URL).openConnection();
            conn.setRequestMethod("POST");
            conn.setConnectTimeout(1200);
            conn.setReadTimeout(2000);
            conn.setDoOutput(true);
            conn.getOutputStream().close();
            return conn.getResponseCode() == 200;
        } catch (Exception ignored) {
            return false;
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
    }

    private static String formatPorts(JSONArray ports) {
        if (ports == null || ports.length() == 0) {
            return "";
        }
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < ports.length(); i++) {
            JSONObject p = ports.optJSONObject(i);
            if (p == null) {
                continue;
            }
            if (sb.length() > 0) {
                sb.append(", ");
            }
            int guest = p.optInt("guest", 0);
            int lan = p.optInt("lan", 0);
            String name = p.optString("name", "");
            if (!name.isEmpty()) {
                sb.append(name).append(':');
            }
            sb.append(guest);
            if (lan > 0 && lan != guest) {
                sb.append("->").append(lan);
            }
        }
        return sb.toString();
    }

    public static String readStream(InputStream is) throws Exception {
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        byte[] buf = new byte[4096];
        int n;
        while ((n = is.read(buf)) != -1) {
            bos.write(buf, 0, n);
        }
        return new String(bos.toByteArray(), StandardCharsets.UTF_8);
    }
}
