package com.lx04.study;

import android.util.Base64;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;

import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

/** Bounded RFC 6455 transport for one voice session, with cancellable socket I/O. */
final class VoiceSocket {
    private static final int MAX_MESSAGE = 16 * 1024;
    private static final String GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11";
    private final SecureRandom random = new SecureRandom();
    private final Object writer = new Object();
    private final byte[] outgoing = new byte[MAX_MESSAGE + 8];
    private final byte[] mask = new byte[4];
    private Socket socket;
    private boolean closed;
    private InputStream in;
    private OutputStream out;

    static final class HandshakeException extends IOException {
        final int status;
        HandshakeException(int status) { super("WebSocket HTTP " + status); this.status = status; }
    }

    void connect(URI uri, String token) throws Exception {
        boolean tls = "https".equalsIgnoreCase(uri.getScheme());
        if (!tls && !"http".equalsIgnoreCase(uri.getScheme())) throw new IOException("Invalid server URL");
        String host = uri.getHost();
        if (host == null || uri.getRawUserInfo() != null || token.contains("\r") || token.contains("\n")) {
            throw new IOException("Invalid server address or token");
        }
        int port = uri.getPort() < 0 ? (tls ? 443 : 80) : uri.getPort();
        String dnsHost = host.startsWith("[") ? host.substring(1, host.length() - 1) : host;
        Socket raw = new Socket();
        setSocket(raw);
        raw.connect(new InetSocketAddress(dnsHost, port), 6000);
        raw.setTcpNoDelay(true);
        raw.setSoTimeout(6000);
        Socket connected = raw;
        if (tls) {
            SSLSocketFactory factory = (SSLSocketFactory) SSLSocketFactory.getDefault();
            SSLSocket ssl = (SSLSocket) factory.createSocket(raw, dnsHost, port, true);
            setSocket(ssl);
            SSLParameters parameters = ssl.getSSLParameters();
            parameters.setEndpointIdentificationAlgorithm("HTTPS");
            ssl.setSSLParameters(parameters);
            ssl.startHandshake();
            connected = ssl;
        }
        out = connected.getOutputStream();
        in = new BufferedInputStream(connected.getInputStream());
        byte[] nonce = new byte[16];
        random.nextBytes(nonce);
        String key = Base64.encodeToString(nonce, Base64.NO_WRAP);
        String target = uri.getRawPath();
        if (uri.getRawQuery() != null) target += "?" + uri.getRawQuery();
        String request = "GET " + target + " HTTP/1.1\r\nHost: " + host + ":" + port
                + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"
                + "Sec-WebSocket-Key: " + key + "\r\n"
                + (token.isEmpty() ? "" : "X-Device-Token: " + token + "\r\n") + "\r\n";
        out.write(request.getBytes(StandardCharsets.UTF_8));
        out.flush();
        String[] status = headerLine(in).split(" ", 3);
        if (status.length < 2 || !"HTTP/1.1".equals(status[0])) throw new IOException("Invalid HTTP response");
        int code = Integer.parseInt(status[1]);
        if (code != 101) throw new HandshakeException(code);
        Map<String, String> headers = new HashMap<>();
        for (int count = 0; ; count++) {
            String line = headerLine(in);
            if (line.isEmpty()) break;
            int colon = line.indexOf(':');
            if (colon <= 0 || count >= 32) throw new IOException("Invalid upgrade headers");
            headers.put(line.substring(0, colon).trim().toLowerCase(Locale.US), line.substring(colon + 1).trim());
        }
        String expected = Base64.encodeToString(MessageDigest.getInstance("SHA-1")
                .digest((key + GUID).getBytes(StandardCharsets.US_ASCII)), Base64.NO_WRAP);
        if (!expected.equals(headers.get("sec-websocket-accept"))
                || !"websocket".equalsIgnoreCase(headers.get("upgrade"))
                || !hasUpgrade(headers.get("connection"))
                || headers.containsKey("sec-websocket-extensions") || headers.containsKey("sec-websocket-protocol")) {
            throw new IOException("Invalid WebSocket upgrade");
        }
        connected.setSoTimeout(55000);
    }

    private synchronized void setSocket(Socket next) throws IOException {
        if (closed) {
            next.close();
            throw new IOException("Session ended");
        }
        socket = next;
    }

    synchronized void close() {
        closed = true;
        try { if (socket != null) socket.close(); } catch (IOException ignored) { }
    }

    void sendControl(String type) throws IOException {
        send(1, ("{\"type\":\"" + type + "\"}").getBytes(StandardCharsets.UTF_8));
    }

    void sendPCM(byte[] pcm) throws IOException { send(2, pcm); }

    private void send(int opcode, byte[] data) throws IOException {
        synchronized (writer) {
            random.nextBytes(mask);
            int p = 0;
            outgoing[p++] = (byte) (0x80 | opcode);
            if (data.length < 126) {
                outgoing[p++] = (byte) (0x80 | data.length);
            } else {
                outgoing[p++] = (byte) (0x80 | 126);
                outgoing[p++] = (byte) (data.length >> 8);
                outgoing[p++] = (byte) data.length;
            }
            System.arraycopy(mask, 0, outgoing, p, 4);
            p += 4;
            for (int i = 0; i < data.length; i++) outgoing[p + i] = (byte) (data[i] ^ mask[i & 3]);
            out.write(outgoing, 0, p + data.length);
        }
    }

    static final class Message {
        final boolean pcm;
        final byte[] data;

        Message(boolean pcm, byte[] data) { this.pcm = pcm; this.data = data; }
        String text() { return new String(data, StandardCharsets.UTF_8); }
    }

    Message receive() throws IOException {
        ByteArrayOutputStream message = new ByteArrayOutputStream();
        int messageOpcode = 0;
        for (;;) {
            int first = octet(in), second = octet(in);
            boolean finalFrame = (first & 0x80) != 0;
            int opcode = first & 15, length = second & 127;
            if ((first & 0x70) != 0 || (second & 128) != 0 || length == 127) throw new IOException("Invalid frame");
            if (opcode >= 8 && (!finalFrame || length > 125)) throw new IOException("Invalid control frame");
            if (length == 126) length = (octet(in) << 8) | octet(in);
            if (length > MAX_MESSAGE - message.size()) throw new IOException("Voice frame is too large");
            byte[] data = new byte[length];
            for (int offset = 0; offset < length;) {
                int n = in.read(data, offset, length - offset);
                if (n < 0) throw new EOFException();
                offset += n;
            }
            switch (opcode) {
                case 8: send(8, data); return null;
                case 9: send(10, data); continue;
                case 10: continue;
                case 0: if (messageOpcode == 0) throw new IOException("Unexpected continuation"); break;
                case 1:
                case 2:
                    if (messageOpcode != 0) throw new IOException("Incomplete message");
                    messageOpcode = opcode;
                    break;
                default: throw new IOException("Unexpected voice frame");
            }
            message.write(data, 0, data.length);
            if (finalFrame) return new Message(messageOpcode == 2, message.toByteArray());
        }
    }

    private static boolean hasUpgrade(String value) {
        if (value == null) return false;
        for (String part : value.split(",")) if ("upgrade".equalsIgnoreCase(part.trim())) return true;
        return false;
    }

    private static int octet(InputStream in) throws IOException {
        int n = in.read();
        if (n < 0) throw new EOFException();
        return n;
    }

    private static String headerLine(InputStream in) throws IOException {
        ByteArrayOutputStream line = new ByteArrayOutputStream();
        while (line.size() < 2048) {
            int next = octet(in);
            if (next == '\r' && octet(in) == '\n') return new String(line.toByteArray(), StandardCharsets.US_ASCII);
            if (next == '\r' || next == '\n') throw new IOException("Invalid HTTP header");
            line.write(next);
        }
        throw new IOException("HTTP header is too long");
    }
}
