package com.lx04.study;

import android.os.Handler;
import android.os.Looper;
import android.util.Base64;
import android.util.Log;

import org.json.JSONObject;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;

import javax.net.ssl.SSLSocketFactory;

/**
 * Zero-dependency RFC 6455 WebSocket client for instant push notifications from Go StudyHub.
 */
public class DeviceWsClient {
    private static final String TAG = "LX04-WS";

    public interface Listener {
        void onEvent(JSONObject event);
        void onConnectionChanged(boolean connected);
    }

    private final ApiClient api;
    private final Listener listener;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private volatile boolean running = false;
    private volatile Socket currentSocket;
    private Thread thread;

    public DeviceWsClient(ApiClient api, Listener listener) {
        this.api = api;
        this.listener = listener;
    }

    public void start() {
        if (running) return;
        running = true;
        thread = new Thread(new Runnable() {
            @Override
            public void run() {
                while (running) {
                    try {
                        connectAndLoop();
                    } catch (Throwable t) {
                        Log.w(TAG, "WS disconnected: " + t.getMessage());
                    } finally {
                        closeSocket();
                        notifyConn(false, null);
                    }
                    if (!running) break;
                    try { Thread.sleep(5000); } catch (InterruptedException ignored) {}
                }
            }
        }, "LX04-WS");
        thread.start();
    }

    public void reconnect() {
        closeSocket();
    }

    public void stop() {
        running = false;
        closeSocket();
    }

    private void closeSocket() {
        Socket s = currentSocket;
        currentSocket = null;
        if (s != null) {
            try { s.close(); } catch (Throwable ignored) {}
        }
    }

    private boolean sameConnection(ApiClient connection) {
        return connection.getBaseUrl().equals(api.getBaseUrl()) && connection.getDeviceToken().equals(api.getDeviceToken());
    }

    private void notifyConn(final boolean ok, final ApiClient connection) {
        if (listener == null) return;
        ui.post(new Runnable() {
            @Override public void run() { if (connection == null || sameConnection(connection)) listener.onConnectionChanged(ok); }
        });
    }

    private void connectAndLoop() throws Exception {
        final ApiClient connection = api.snapshot();
        String fullHttp = connection.buildFullUrl("/api/v1/ws/device");
        String metaQuery = connection.getDeviceMetaQuery();
        if (!metaQuery.isEmpty()) {
            fullHttp += (fullHttp.contains("?") ? "" : "?") + (fullHttp.contains("?") ? metaQuery : metaQuery.substring(1));
        }
        URI uri = new URI(fullHttp);
        boolean tls = "https".equalsIgnoreCase(uri.getScheme());
        String host = uri.getHost();
        int port = uri.getPort();
        if (port <= 0) port = tls ? 443 : 80;
        String path = uri.getRawPath();
        if (uri.getRawQuery() != null && !uri.getRawQuery().isEmpty()) {
            path += "?" + uri.getRawQuery();
        }

        Socket sock = tls
                ? SSLSocketFactory.getDefault().createSocket(host, port)
                : new Socket(host, port);
        sock.setKeepAlive(true);
        sock.setSoTimeout(70000);
        currentSocket = sock;

        byte[] keyBytes = new byte[16];
        new SecureRandom().nextBytes(keyBytes);
        String wsKey = Base64.encodeToString(keyBytes, Base64.NO_WRAP);

        OutputStream os = sock.getOutputStream();
        String req = "GET " + path + " HTTP/1.1\r\n"
                + "Host: " + host + ":" + port + "\r\n"
                + "Upgrade: websocket\r\n"
                + "Connection: Upgrade\r\n"
                + "Sec-WebSocket-Key: " + wsKey + "\r\n"
                + "Sec-WebSocket-Version: 13\r\n\r\n";
        os.write(req.getBytes(StandardCharsets.UTF_8));
        os.flush();

        BufferedInputStream is = new BufferedInputStream(sock.getInputStream());
        String statusLine = readHeaderLine(is);
        if (statusLine == null || !statusLine.contains("101")) {
            throw new Exception("Handshake failed: " + statusLine);
        }
        String hdr;
        while ((hdr = readHeaderLine(is)) != null && !hdr.isEmpty()) {
            // consume response headers
        }

        Log.i(TAG, "WebSocket connected to " + host + ":" + port);
        notifyConn(true, connection);

        while (running && !sock.isClosed() && sameConnection(connection)) {
            int b0 = is.read();
            if (b0 < 0) break;
            int b1 = is.read();
            if (b1 < 0) break;

            int opcode = b0 & 0x0F;
            boolean masked = (b1 & 0x80) != 0;
            long len = b1 & 0x7F;
            if (len == 126) {
                int h = is.read(), l = is.read();
                if (h < 0 || l < 0) break;
                len = ((h & 0xFF) << 8) | (l & 0xFF);
            } else if (len == 127) {
                len = 0;
                for (int i = 0; i < 8; i++) {
                    int x = is.read();
                    if (x < 0) return;
                    len = (len << 8) | (x & 0xFF);
                }
            }
            if (len > 1024 * 1024) break;

            byte[] mask = null;
            if (masked) {
                mask = new byte[4];
                if (!readFully(is, mask, 4)) break;
            }
            byte[] payload = new byte[(int) len];
            if (len > 0 && !readFully(is, payload, (int) len)) break;
            if (masked && mask != null) {
                for (int i = 0; i < payload.length; i++) {
                    payload[i] = (byte) (payload[i] ^ mask[i % 4]);
                }
            }

            if (opcode == 0x8) {
                break; // Close
            } else if (opcode == 0x9) {
                sendPong(os, payload);
            } else if (opcode == 0x1) {
                final String text = new String(payload, StandardCharsets.UTF_8);
                try {
                    final JSONObject obj = new JSONObject(text);
                    if (listener != null) {
                        ui.post(new Runnable() {
                            @Override public void run() { if (sameConnection(connection)) listener.onEvent(obj); }
                        });
                    }
                } catch (Exception ignored) {
                }
            }
        }
    }

    private static void sendPong(OutputStream os, byte[] data) throws Exception {
        byte[] mask = new byte[]{0x12, 0x34, 0x56, 0x78};
        ByteArrayOutputStream frame = new ByteArrayOutputStream();
        frame.write(0x8A); // FIN + Pong
        int len = Math.min(data.length, 125);
        frame.write(0x80 | len);
        frame.write(mask);
        for (int i = 0; i < len; i++) {
            frame.write(data[i] ^ mask[i % 4]);
        }
        os.write(frame.toByteArray());
        os.flush();
    }

    private static String readHeaderLine(InputStream is) throws Exception {
        ByteArrayOutputStream bos = new ByteArrayOutputStream();
        int prev = -1, cur;
        while ((cur = is.read()) >= 0) {
            if (cur == '\n' && prev == '\r') {
                byte[] b = bos.toByteArray();
                return new String(b, 0, Math.max(0, b.length - 1), StandardCharsets.UTF_8);
            }
            bos.write(cur);
            prev = cur;
        }
        return null;
    }

    private static boolean readFully(InputStream is, byte[] buf, int len) throws Exception {
        int off = 0;
        while (off < len) {
            int n = is.read(buf, off, len - off);
            if (n <= 0) return false;
            off += n;
        }
        return true;
    }
}
