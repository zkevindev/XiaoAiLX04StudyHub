package com.lx04.study;

/** Detects sustained near-end sound on the echo-cancelled input. Owned by the mic thread. */
final class VoiceBargeIn {
    private static final byte[][] NO_FRAMES = new byte[0][];

    private final byte[][] buffer;
    private Playback reply;
    private int next, size, frames, consecutive;
    private double echoFloor;
    private boolean triggered;

    VoiceBargeIn(int frameBytes) {
        buffer = new byte[32][frameBytes];
    }

    // Each instance identifies one actual playback. MP3 clips are opened
    // individually and need more time for the playback echo to stabilize.
    static final class Playback {
        final int warmupFrames, speechFrames, bufferFrames;
        final double minimumSpeechRms, echoMultiplier;

        Playback(boolean mp3) {
            warmupFrames = mp3 ? 17 : 10;
            speechFrames = mp3 ? 11 : 6;
            bufferFrames = mp3 ? 32 : 25;
            minimumSpeechRms = mp3 ? 300 : 180;
            echoMultiplier = mp3 ? 3.0 : 2.5;
        }
    }

    boolean accept(Playback playback, byte[] pcm, double rms) {
        if (reply != playback) {
            reset();
            reply = playback;
        }
        remember(pcm);
        if (triggered) return false;

        if (++frames <= reply.warmupFrames) {
            echoFloor += (rms - echoFloor) / frames;
            return false;
        }
        if (rms < Math.max(reply.minimumSpeechRms, reply.echoMultiplier * echoFloor)) {
            echoFloor += (rms - echoFloor) * 0.05;
            consecutive = 0;
            return false;
        }
        triggered = ++consecutive >= reply.speechFrames;
        return triggered;
    }

    void remember(byte[] pcm) {
        if (reply == null) return;
        System.arraycopy(pcm, 0, buffer[next], 0, pcm.length);
        next = (next + 1) % reply.bufferFrames;
        size = Math.min(size + 1, reply.bufferFrames);
    }

    byte[][] drain() {
        if (!triggered) return NO_FRAMES;
        byte[][] ordered = new byte[size][];
        int first = (next + reply.bufferFrames - size) % reply.bufferFrames;
        for (int i = 0; i < size; i++) ordered[i] = buffer[(first + i) % reply.bufferFrames];
        reset();
        return ordered;
    }

    void reset() {
        reply = null;
        next = size = frames = consecutive = 0;
        echoFloor = 0;
        triggered = false;
    }
}
