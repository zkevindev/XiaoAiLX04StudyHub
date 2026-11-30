package com.lx04.study;

import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.os.Process;
import android.os.SystemClock;
import android.util.Log;

import java.io.DataInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

/** Plays a complete, local, 24 kHz mono PCM16 WAV without the platform MP3 decoder. */
final class LocalSpeechPcmPlayer {
    interface Listener {
        void onStarted();
        void onFinished(boolean started, String error);
    }

    private static final String TAG = "LX04-Speech";
    private static final int SAMPLE_RATE = 24000;
    private static final int FRAME_BYTES = 2;
    private static final int BUFFER_FRAMES = SAMPLE_RATE * 3 / 2;
    private static final int PREFILL_FRAMES = SAMPLE_RATE * 3 / 4;
    private static final int STALL_MS = 2000;
    private static final int POLL_MS = 4;

    private final File source;
    private final Listener listener;
    private final Thread worker;
    private final Object pauseLock = new Object();
    private volatile boolean stopped;
    private volatile boolean paused;

    // The worker owns the counters and the AudioTrack for its entire lifetime.
    private long sourceFrames;
    private long writtenBytes;
    private long startedAt = -1;
    private int underrunsBeforeDrain = -1;

    LocalSpeechPcmPlayer(File source, Listener listener) {
        this.source = source;
        this.listener = listener;
        worker = new Thread(this::play, "LX04-LocalSpeech");
    }

    void start() {
        worker.start();
    }

    void stop() {
        stopped = true;
        worker.interrupt();
    }

    void setPaused(boolean paused) {
        synchronized (pauseLock) {
            this.paused = paused;
            pauseLock.notifyAll();
        }
    }

    private void play() {
        AudioTrack track = null;
        String error = null;
        String phase = "wav";
        try (DataInputStream input = new DataInputStream(new FileInputStream(source))) {
            if (stopped) return;
            Process.setThreadPriority(Process.THREAD_PRIORITY_AUDIO);
            long length = readWavLength(input, source.length());
            sourceFrames = length / FRAME_BYTES;
            phase = "prefill";
            int minimum = AudioTrack.getMinBufferSize(SAMPLE_RATE, AudioFormat.CHANNEL_OUT_MONO,
                    AudioFormat.ENCODING_PCM_16BIT);
            if (minimum <= 0) throw new IOException("PCM buffer unavailable");
            track = new AudioTrack.Builder()
                    .setAudioAttributes(new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA)
                            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
                    .setAudioFormat(new AudioFormat.Builder().setSampleRate(SAMPLE_RATE)
                            .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                            .setEncoding(AudioFormat.ENCODING_PCM_16BIT).build())
                    .setBufferSizeInBytes(Math.max(BUFFER_FRAMES * FRAME_BYTES, minimum))
                    .setTransferMode(AudioTrack.MODE_STREAM).build();
            if (track.getState() != AudioTrack.STATE_INITIALIZED || track.getBufferSizeInFrames() <= 0)
                throw new IOException("PCM track unavailable");

            long capacity = (long) track.getBufferSizeInFrames() * FRAME_BYTES;
            // Fill the ring for short clips so they meet the platform's start threshold.
            // Only actual source frames count toward completion.
            long prefill = length < capacity ? capacity : Math.min(capacity, PREFILL_FRAMES * FRAME_BYTES);
            byte[] buffer = new byte[8192];
            long read = 0;
            while (!stopped && writtenBytes < prefill) {
                int count = (int) Math.min(buffer.length, prefill - writtenBytes);
                int sourceCount = (int) Math.min(count, length - read);
                input.readFully(buffer, 0, sourceCount);
                if (sourceCount < count) Arrays.fill(buffer, sourceCount, count, (byte) 0);
                read += sourceCount;
                write(track, buffer, count, false);
            }
            waitIfPaused(null);
            if (stopped) return;
            Log.i(TAG, "pcm_start frames=" + sourceFrames + " prefill_frames=" + writtenBytes / FRAME_BYTES
                    + " buffer_frames=" + track.getBufferSizeInFrames() + " underruns=" + track.getUnderrunCount());
            track.play();
            startedAt = SystemClock.elapsedRealtime();
            listener.onStarted();

            phase = "write";
            while (!stopped && read < length) {
                int count = (int) Math.min(buffer.length, length - read);
                input.readFully(buffer, 0, count);
                read += count;
                write(track, buffer, count, true);
            }
            if (!stopped) {
                phase = "drain";
                underrunsBeforeDrain = track.getUnderrunCount();
                drain(track);
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            error = "语音播放中断";
        } catch (IOException | RuntimeException e) {
            Log.w(TAG, "pcm_error phase=" + phase + " type=" + e.getClass().getSimpleName()
                    + " started=" + (startedAt >= 0));
            error = "无法播放本地语音";
        } finally {
            if (track != null) releaseTrack(track, startedAt >= 0 && error == null && !stopped);
            if (!stopped) listener.onFinished(startedAt >= 0, error);
        }
    }

    private void write(AudioTrack track, byte[] buffer, int length, boolean playing) throws IOException, InterruptedException {
        long lastWrite = SystemClock.elapsedRealtime();
        for (int offset = 0; !stopped && offset < length;) {
            if (playing && waitIfPaused(track)) lastWrite = SystemClock.elapsedRealtime();
            if (stopped) return;
            int count = track.write(buffer, offset, length - offset, AudioTrack.WRITE_NON_BLOCKING);
            if (count < 0 || count % FRAME_BYTES != 0) throw new IOException("PCM write failed");
            if (count == 0) {
                if (!playing || SystemClock.elapsedRealtime() - lastWrite >= STALL_MS)
                    throw new IOException("PCM write stalled");
                Thread.sleep(POLL_MS);
            } else {
                offset += count;
                writtenBytes += count;
                lastWrite = SystemClock.elapsedRealtime();
            }
        }
    }

    private void drain(AudioTrack track) throws IOException, InterruptedException {
        long head = playbackHead(track);
        long lastAdvance = SystemClock.elapsedRealtime();
        long deadline = drainDeadline(head, lastAdvance);
        while (!stopped && head < sourceFrames) {
            if (waitIfPaused(track)) {
                lastAdvance = SystemClock.elapsedRealtime();
                deadline = drainDeadline(head, lastAdvance);
            }
            if (stopped) return;
            long now = SystemClock.elapsedRealtime();
            long position = playbackHead(track);
            if (position > head) {
                head = position;
                lastAdvance = now;
            }
            if (head >= sourceFrames) return;
            if (now - lastAdvance >= STALL_MS || now >= deadline) throw new IOException("PCM playback stalled");
            Thread.sleep(POLL_MS);
        }
    }

    private long drainDeadline(long head, long now) {
        return now + (sourceFrames - head) * 1000 / SAMPLE_RATE + STALL_MS;
    }

    private boolean waitIfPaused(AudioTrack track) throws InterruptedException {
        if (!paused) return false;
        if (track != null) track.pause();
        synchronized (pauseLock) {
            while (paused && !stopped) pauseLock.wait();
        }
        if (track != null && !stopped) track.play();
        return true;
    }

    private void releaseTrack(AudioTrack track, boolean completed) {
        try {
            if (track.getState() != AudioTrack.STATE_INITIALIZED) return;
            long elapsed = startedAt < 0 ? 0 : SystemClock.elapsedRealtime() - startedAt;
            Log.i(TAG, "pcm_end source_bytes=" + sourceFrames * FRAME_BYTES + " written_bytes=" + writtenBytes
                    + " played_frames=" + playbackHead(track) + " elapsed_ms=" + elapsed
                    + " underruns_before_drain=" + underrunsBeforeDrain + " underruns=" + track.getUnderrunCount()
                    + " stopped=" + stopped);
            if (completed) track.stop();
            else {
                track.pause();
                track.flush();
            }
        } catch (RuntimeException ignored) {
            // Release even if the track was never initialized or already failed.
        } finally {
            try { track.release(); } catch (RuntimeException ignored) { }
        }
    }

    private static long playbackHead(AudioTrack track) {
        return Integer.toUnsignedLong(track.getPlaybackHeadPosition());
    }

    private static long readWavLength(DataInputStream input, long fileLength) throws IOException {
        byte[] header = new byte[44];
        input.readFully(header);
        ByteBuffer wav = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN);
        if (wav.getInt() != 0x46464952 || Integer.toUnsignedLong(wav.getInt()) != fileLength - 8
                || wav.getInt() != 0x45564157 || wav.getInt() != 0x20746d66 || wav.getInt() != 16
                || wav.getShort() != 1 || wav.getShort() != 1 || wav.getInt() != SAMPLE_RATE
                || wav.getInt() != SAMPLE_RATE * FRAME_BYTES || wav.getShort() != FRAME_BYTES
                || wav.getShort() != 16 || wav.getInt() != 0x61746164)
            throw new IOException("Unsupported WAV header");
        long length = Integer.toUnsignedLong(wav.getInt());
        if (length == 0 || length % FRAME_BYTES != 0 || length != fileLength - header.length)
            throw new IOException("Incomplete WAV audio");
        return length;
    }
}
