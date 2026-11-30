package com.lx04.study;

import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.os.Process;
import android.os.SystemClock;

import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.TimeUnit;

/** Bounded playback of signed 24 kHz mono PCM from a streamed voice reply. */
final class VoiceStreamPlayer {
    interface Listener { void finished(boolean ok); }

    private static final int RATE = 24000;
    private final ArrayBlockingQueue<byte[]> queue = new ArrayBlockingQueue<>(60);
    private final Runnable started;
    private final Listener listener;
    private final Thread worker;
    private volatile boolean cancelled, ended;

    VoiceStreamPlayer(Runnable started, Listener listener) {
        this.started = started;
        this.listener = listener;
        worker = new Thread(this::run, "LX04-VoicePlay");
        worker.start();
    }

    boolean offer(byte[] pcm) throws InterruptedException {
        while (!cancelled && !ended) {
            if (queue.offer(pcm, 100, TimeUnit.MILLISECONDS)) return true;
        }
        return false;
    }

    void finish() { ended = true; }

    void cancel() {
        cancelled = true;
        queue.clear();
        worker.interrupt();
    }

    private void run() {
        AudioTrack track = null;
        boolean ok = false;
        try {
            Process.setThreadPriority(Process.THREAD_PRIORITY_AUDIO);
            AudioAttributes attributes = new AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build();
            AudioFormat format = new AudioFormat.Builder().setSampleRate(RATE)
                    .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                    .setEncoding(AudioFormat.ENCODING_PCM_16BIT).build();
            int minimum = AudioTrack.getMinBufferSize(RATE, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT);
            if (minimum <= 0 || cancelled) return;
            track = new AudioTrack.Builder().setAudioAttributes(attributes).setAudioFormat(format)
                    .setBufferSizeInBytes(Math.max(4800, minimum)).setTransferMode(AudioTrack.MODE_STREAM).build();
            if (track.getState() != AudioTrack.STATE_INITIALIZED) return;
            track.play();
            int written = 0;
            while (!cancelled) {
                if (ended && queue.isEmpty()) {
                    long deadline = SystemClock.elapsedRealtime() + 4000;
                    while (!cancelled && track.getPlaybackHeadPosition() < written / 2) {
                        if (SystemClock.elapsedRealtime() >= deadline) return;
                        Thread.sleep(10);
                    }
                    ok = true;
                    break;
                }
                byte[] frame = queue.poll(30, TimeUnit.MILLISECONDS);
                if (frame == null) continue;
                long lastWrite = SystemClock.elapsedRealtime();
                for (int offset = 0; offset < frame.length && !cancelled;) {
                    int n = track.write(frame, offset, frame.length - offset, AudioTrack.WRITE_NON_BLOCKING);
                    if (n < 0) return;
                    if (n == 0) {
                        if (SystemClock.elapsedRealtime() - lastWrite > 2000) return;
                        Thread.sleep(5);
                    } else {
                        if (written == 0) started.run();
                        lastWrite = SystemClock.elapsedRealtime();
                    }
                    offset += n;
                    written += n;
                }
            }
        } catch (InterruptedException ignored) {
            Thread.currentThread().interrupt();
        } catch (RuntimeException ignored) {
        } finally {
            if (track != null) {
                try { track.pause(); track.flush(); } catch (RuntimeException ignored) { }
                try { track.release(); } catch (RuntimeException ignored) { }
            }
            ended = true;
            queue.clear();
            if (!cancelled) listener.finished(ok);
        }
    }
}
