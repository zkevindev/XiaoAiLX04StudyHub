package com.lx04.study;

import android.content.Context;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioRecord;
import android.media.MediaPlayer;
import android.media.MediaRecorder;
import android.media.ToneGenerator;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.logging.Logger;

/**
 * Native 16kHz PCM/WAV microphone recorder (manual + auto-VAD) & MediaPlayer audio streamer for LX04.
 */
public class AudioHelper {
    private static final Logger SPEECH_LOG = Logger.getLogger("LX04-Speech");
    private static final int SAMPLE_RATE = 16000;
    private static final int MAX_CACHED_SPEECH_BYTES = 2 * 1024 * 1024;
    private static final int MAX_CACHED_WAV_BYTES = 16 * 1024 * 1024;
    private final Context ctx;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final ThreadPoolExecutor speechDownloads = new ThreadPoolExecutor(1, 1, 15,
            TimeUnit.SECONDS, new LinkedBlockingQueue<>(), task -> {
                Thread thread = new Thread(task, "LX04-SpeechDownload");
                thread.setDaemon(true);
                return thread;
            });
    private final ThreadPoolExecutor teacherDownloads = new ThreadPoolExecutor(2, 2, 15,
            TimeUnit.SECONDS, new LinkedBlockingQueue<>(), task -> {
                Thread thread = new Thread(task, "LX04-TeacherSpeech");
                thread.setDaemon(true);
                return thread;
            });
    private SpeechDownload speechDownload;
    private Future<?> speechPrefetch;
    private String prefetchUrl;
    private MediaPlayer player;
    private LocalSpeechPcmPlayer localSpeechPlayer;
    private boolean localSpeechPaused;
    private long playbackGeneration;
    private String playbackText = "";
    private String pendingTeacherUrl;
    private boolean musicPlayback;
    private boolean preparingPlayback;
    private final AtomicBoolean recording = new AtomicBoolean(false);
    private Thread recordThread;
    private File currentWav;
    private PlaybackLifecycleListener lifecycleListener;

    public interface PlayCallback {
        void onState(boolean playing, String error);
    }

    public interface PlaybackLifecycleListener {
        void onPlaybackActiveChanged(boolean active);
    }

    public interface VadCallback {
        void onSpeechStart();
        void onLevel(double rms);
        void onFinished(File wavFile, boolean heardSpeech);
    }

    public AudioHelper(Context ctx) {
        this.ctx = ctx.getApplicationContext();
        speechDownloads.allowCoreThreadTimeOut(true);
        teacherDownloads.allowCoreThreadTimeOut(true);
    }

    public void setPlaybackLifecycleListener(PlaybackLifecycleListener listener) {
        this.lifecycleListener = listener;
    }

    private void notifyPlaybackActive(final boolean active) {
        final PlaybackLifecycleListener l = lifecycleListener;
        final long generation = playbackGeneration;
        if (l != null) {
            ui.post(new Runnable() {
                @Override
                public void run() {
                    if (generation == playbackGeneration) l.onPlaybackActiveChanged(active);
                }
            });
        }
    }

    public boolean isRecording() {
        return recording.get();
    }

    /** Owns capture and de-interleaving so manual and automatic recording share one clock. */
    private static final class RecordingInput {
        final AudioRecord record;
        final int channels;
        final short[] interleaved;
        final byte[] pcm = new byte[3200];
        int channelCursor;
        long squares;
        RecordingInput(AudioRecord record, int channels) {
            this.record = record; this.channels = channels; interleaved = new short[1600 * channels];
        }
        int readMono() {
            int n = record.read(interleaved, 0, interleaved.length, AudioRecord.READ_NON_BLOCKING);
            if (n <= 0) return n;
            int count = 0; squares = 0;
            for (int i = 0; i < n; i++) {
                short value = interleaved[i];
                if (channelCursor == 0) {
                    pcm[count * 2] = (byte)(value & 0xff);
                    pcm[count * 2 + 1] = (byte)((value >> 8) & 0xff);
                    squares += (long)value * value; count++;
                }
                channelCursor = (channelCursor + 1) % channels;
            }
            return count;
        }
        void close() {
            try { record.stop(); } catch (Throwable ignored) { }
            try { record.release(); } catch (Throwable ignored) { }
        }
    }

    private static RecordingInput openRecordingInput() {
        // The LX04 mono HAL returns interleaved data at twice its advertised sample clock.
        for (int[] mode : new int[][]{{MediaRecorder.AudioSource.VOICE_RECOGNITION, 2}, {MediaRecorder.AudioSource.MIC, 2},
                {MediaRecorder.AudioSource.VOICE_RECOGNITION, 1}, {MediaRecorder.AudioSource.MIC, 1}}) {
            AudioRecord record = null;
            try {
                int mask = mode[1] == 2 ? AudioFormat.CHANNEL_IN_STEREO : AudioFormat.CHANNEL_IN_MONO;
                int buffer = Math.max(6400 * mode[1], AudioRecord.getMinBufferSize(SAMPLE_RATE, mask, AudioFormat.ENCODING_PCM_16BIT));
                record = new AudioRecord(mode[0], SAMPLE_RATE, mask, AudioFormat.ENCODING_PCM_16BIT, buffer);
                if (record.getState() == AudioRecord.STATE_INITIALIZED) {
                    record.startRecording();
                    if (record.getRecordingState() == AudioRecord.RECORDSTATE_RECORDING) return new RecordingInput(record, mode[1]);
                }
            } catch (Throwable ignored) { }
            if (record != null) try { record.release(); } catch (Throwable ignored) { }
        }
        return null;
    }

    public boolean startRecording() {
        if (recording.get() || (recordThread != null && recordThread.isAlive())) return false;
        currentWav = null;
        final RecordingInput input = openRecordingInput();
        if (input == null) return false;
        stopPlayback();
        final File output = new File(ctx.getCacheDir(), "record_tmp.wav");
        currentWav = output; recording.set(true);
        recordThread = new Thread(new Runnable() {
            @Override public void run() {
                ByteArrayOutputStream pcm = new ByteArrayOutputStream();
                try {
                    while (recording.get()) {
                        int n = input.readMono();
                        if (n < 0) break;
                        if (n > 0) pcm.write(input.pcm, 0, n * 2);
                        else Thread.sleep(20);
                    }
                } catch (Throwable ignored) {
                } finally { input.close(); recording.set(false); }
                writeWav(output, pcm.toByteArray(), SAMPLE_RATE);
            }
        }, "LX04-Rec");
        recordThread.start();
        return true;
    }

    /** Calibrate 250ms of audio; wait up to 4.5s, stop after 1.3s silence, cap at 8.5s. */
    public boolean startAutoVadRecording(final VadCallback cb) {
        if (recording.get() || (recordThread != null && recordThread.isAlive())) return false;
        currentWav = null;
        final RecordingInput input = openRecordingInput();
        if (input == null) return false;
        stopPlayback();
        final File output = new File(ctx.getCacheDir(), "record_vad.wav");
        currentWav = output; recording.set(true);
        recordThread = new Thread(new Runnable() {
            @Override public void run() {
                ByteArrayOutputStream pcm = new ByteArrayOutputStream();
                boolean heardSpeech = false;
                long noiseSquares = 0, noiseSamples = 0, candidateSamples = 0;
                double threshold = 40.0, holdThreshold = 30.0;
                long startMs = SystemClock.elapsedRealtime(), lastDataMs = startMs;
                long lastVoiceMs = startMs, lastCandidateMs = startMs;
                try {
                    while (recording.get()) {
                        int n = input.readMono();
                        long now = SystemClock.elapsedRealtime(), elapsed = now - startMs;
                        if (n < 0) break;
                        if (n == 0) {
                            if (elapsed >= 8500L || (!heardSpeech && elapsed >= 4500L) || now - lastDataMs >= 1500L) break;
                            Thread.sleep(20); continue;
                        }
                        lastDataMs = now;
                        pcm.write(input.pcm, 0, n * 2);
                        final double rms = Math.sqrt(input.squares / (double)n);
                        if (cb != null) ui.post(new Runnable() { @Override public void run() { cb.onLevel(rms); } });
                        // Children can speak immediately. Only quiet frames may establish the noise
                        // floor; an opening utterance must not train its own detection threshold upward.
                        if (noiseSamples < SAMPLE_RATE / 4 && rms < 40.0) {
                            noiseSquares += input.squares; noiseSamples += n;
                            if (noiseSamples >= SAMPLE_RATE / 4) {
                                double floor = Math.sqrt(noiseSquares / (double)noiseSamples);
                                threshold = Math.max(40.0, Math.min(2400.0, floor * 1.6 + 8.0));
                                holdThreshold = Math.max(30.0, threshold * 0.65);
                            }
                        }
                        if (!heardSpeech) {
                            if (rms >= threshold) { candidateSamples += n; lastCandidateMs = now; }
                            else if (now - lastCandidateMs > 250L) candidateSamples = 0;
                            if (candidateSamples >= SAMPLE_RATE / 8) {
                                heardSpeech = true; lastVoiceMs = now;
                                if (cb != null) ui.post(new Runnable() { @Override public void run() { cb.onSpeechStart(); } });
                            }
                        }
                        if (heardSpeech && rms >= holdThreshold) lastVoiceMs = now;
                        if (heardSpeech && now - lastVoiceMs >= 1300L) break;
                        if (!heardSpeech && elapsed >= 4500L) break;
                        if (elapsed >= 8500L) break;
                    }
                } catch (Throwable ignored) {
                } finally { input.close(); recording.set(false); }
                // Duration alone is never proof of speech: silent input must not be sent to ASR.
                final boolean okSpeech = heardSpeech;
                if (okSpeech) writeWav(output, pcm.toByteArray(), SAMPLE_RATE);
                final File out = okSpeech ? output : null;
                if (cb != null) ui.post(new Runnable() { @Override public void run() { cb.onFinished(out, okSpeech); } });
            }
        }, "LX04-VadRec");
        recordThread.start();
        return true;
    }

    public File stopRecording() {
        recording.set(false);
        if (recordThread != null) {
            try { recordThread.join(1500); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
            if (!recordThread.isAlive()) recordThread = null;
        }
        return currentWav;
    }

    public String getPlaybackText() { return playbackText; }
    public void playMusicUrl(String url, final PlayCallback cb) {
        playUrl(url, "", cb, null, false, false, false);
        musicPlayback = true;
    }
    public void stopSpeechPlayback() {
        cancelSpeechPrefetch();
        if (!musicPlayback) stopPlayback();
    }
    private static String textFromUrl(String url) {
        if (url == null) return "";
        try {
            String query = new java.net.URI(url).getRawQuery();
            if (query != null) for (String part : query.split("&")) {
                if (part.startsWith("text=")) return java.net.URLDecoder.decode(part.substring(5), "UTF-8");
            }
        } catch (Exception ignored) { }
        return "";
    }
    public void playUrl(String url, final PlayCallback cb) { playUrl(url, textFromUrl(url), cb); }

    /** Returns null for sources outside the StudyHub TTS endpoint. */
    private static String ttsFormatUrl(String url, boolean wav) {
        if (url == null) return null;
        try {
            URI uri = new URI(url);
            if (!"http".equals(uri.getScheme()) && !"https".equals(uri.getScheme())) return null;
            if (uri.getPath() == null || !uri.getPath().endsWith("/api/v1/tts")) return null;
            List<String> query = new ArrayList<>();
            String rawQuery = uri.getRawQuery();
            if (rawQuery != null) {
                for (String part : rawQuery.split("&")) {
                    if (!part.isEmpty() && !part.equals("format") && !part.startsWith("format=")) query.add(part);
                }
            }
            if (wav) query.add("format=wav");
            int fragmentStart = url.indexOf('#');
            String fragment = fragmentStart < 0 ? "" : url.substring(fragmentStart);
            String base = fragmentStart < 0 ? url : url.substring(0, fragmentStart);
            int queryStart = base.indexOf('?');
            if (queryStart >= 0) base = base.substring(0, queryStart);
            return base + (query.isEmpty() ? "" : "?" + String.join("&", query)) + fragment;
        } catch (Exception ignored) {
            return null;
        }
    }

    private File speechCacheFileFor(String url, boolean teacher, boolean wav) {
        if (url == null) return null;
        try {
            URI uri = new URI(url);
            if (!"http".equals(uri.getScheme()) && !"https".equals(uri.getScheme())) return null;
            if (!teacher && !uri.getPath().endsWith("/api/v1/tts")) return null;
            byte[] digest = MessageDigest.getInstance("SHA-256").digest(url.getBytes(StandardCharsets.UTF_8));
            StringBuilder key = new StringBuilder(32);
            for (int i = 0; i < 16; i++) key.append(String.format("%02x", digest[i] & 0xff));
            return new File(new File(ctx.getCacheDir(), "tts_cache"), "speech-" + key + (wav ? ".wav" : ".mp3"));
        } catch (Exception ignored) {
            return null;
        }
    }

    private static boolean validWavLength(File file, int length) throws java.io.IOException {
        if (length <= 44) return false;
        try (DataInputStream header = new DataInputStream(new FileInputStream(file))) {
            return header.readInt() == 0x52494646 // RIFF
                    && Integer.reverseBytes(header.readInt()) == length - 8
                    && header.readInt() == 0x57415645; // WAVE
        }
    }

    private File fetchSpeech(String url, File target, SpeechDownload download, boolean teacher, File legacy) {
        if (target.isFile() && target.length() > 0) {
            target.setLastModified(System.currentTimeMillis());
            return target;
        }
        HttpURLConnection connection = null;
        File temporary = null;
        try {
            File directory = target.getParentFile();
            if (!directory.isDirectory() && !directory.mkdirs()) return null;
            connection = (HttpURLConnection) new URI(url).toURL().openConnection();
            connection.setConnectTimeout(6000);
            connection.setReadTimeout(12000);
            if (download != null) {
                download.connection = connection;
                if (download.cancelled) return null;
            }
            if (connection.getResponseCode() != HttpURLConnection.HTTP_OK) return null;
            boolean wav = false;
            String type = connection.getContentType();
            if (legacy != null) {
                String mediaType = type == null ? "" : type.split(";", 2)[0].trim().toLowerCase(Locale.ROOT);
                wav = mediaType.equals("audio/wav") || mediaType.equals("audio/x-wav") || mediaType.equals("audio/wave");
                if (!wav) {
                    if (!mediaType.equals("audio/mpeg")) return null;
                    // Older servers ignore format=wav. Cache their MP3 under the original URL.
                    target = legacy;
                }
            } else if (teacher && (type == null || !type.regionMatches(true, 0, "audio/", 0, 6))) {
                return null;
            }
            int maximum = wav ? MAX_CACHED_WAV_BYTES : MAX_CACHED_SPEECH_BYTES;
            int expected = connection.getContentLength();
            if (expected == 0 || expected > maximum) return null;
            temporary = File.createTempFile("speech-", ".tmp", directory);
            int copied = 0;
            try (InputStream input = connection.getInputStream(); FileOutputStream output = new FileOutputStream(temporary)) {
                byte[] chunk = new byte[8192];
                int n;
                while ((n = input.read(chunk)) != -1) {
                    if (Thread.currentThread().isInterrupted() || (download != null && download.cancelled)
                            || n > maximum - copied) return null;
                    output.write(chunk, 0, n);
                    copied += n;
                }
            }
            if (copied == 0 || (expected > 0 && copied != expected)
                    || (wav && !validWavLength(temporary, copied))
                    || (download != null && download.cancelled) || !temporary.renameTo(target)) return null;
            pruneTtsCache(directory, target);
            return target;
        } catch (Exception ignored) {
            return null;
        } finally {
            if (temporary != null) temporary.delete();
            if (download != null) download.connection = null;
            disconnect(connection);
        }
    }

    private File fetchTts(String wavUrl, File target, String legacyUrl, File legacy, SpeechDownload download) {
        File ready = fetchSpeech(wavUrl, target, download, false, legacy);
        if (ready != null || Thread.currentThread().isInterrupted() || (download != null && download.cancelled)) {
            return ready;
        }
        // If WAV is unavailable, only play a complete local MP3.
        return fetchSpeech(legacyUrl, legacy, download, false, null);
    }

    private final class SpeechDownload {
        final ThreadPoolExecutor worker;
        volatile HttpURLConnection connection;
        volatile boolean cancelled;
        Future<?> future;

        SpeechDownload(boolean teacher) {
            worker = teacher ? teacherDownloads : speechDownloads;
        }

        void cancel() {
            cancelled = true;
            if (future != null) {
                future.cancel(true);
                if (future instanceof Runnable) worker.remove((Runnable) future);
            }
            disconnectInBackground(connection);
        }
    }

    void prefetchSpeech(String url) {
        String wavUrl = ttsFormatUrl(url, true);
        File target = speechCacheFileFor(wavUrl, false, true);
        if (target == null || target.isFile() || speechDownloads.isShutdown()) return;
        if (url.equals(prefetchUrl) && speechPrefetch != null && !speechPrefetch.isDone()) return;
        cancelSpeechPrefetch();
        prefetchUrl = url;
        String legacyUrl = ttsFormatUrl(url, false);
        File legacy = speechCacheFileFor(legacyUrl, false, false);
        speechPrefetch = speechDownloads.submit(() -> fetchTts(wavUrl, target, legacyUrl, legacy, null));
    }

    final class VoicePrefetch {
        private volatile boolean cancelled;
        private volatile HttpURLConnection connection;
        private Future<?> download;
        private File readyFile;
        private boolean finished;

        boolean isFinished() { return finished; }

        File takeFile() {
            File result = readyFile;
            readyFile = null;
            return result;
        }

        void cancel() {
            cancelled = true;
            cancelDownload(download);
            if (readyFile != null) {
                readyFile.delete();
                readyFile = null;
            }
            disconnectInBackground(connection);
        }

        private void complete(File file, Runnable callback) {
            if (cancelled) {
                if (file != null) file.delete();
                return;
            }
            readyFile = file;
            finished = true;
            callback.run();
        }

        private File fetch(String url, String deviceToken) {
            File temporary = null;
            boolean complete = false;
            long deadline = SystemClock.elapsedRealtime() + 12000;
            try {
                File directory = new File(ctx.getCacheDir(), "voice_segments");
                if (!directory.isDirectory() && !directory.mkdirs()) return null;
                File[] files = directory.listFiles((dir, name) -> name.startsWith("voice-") && name.endsWith(".mp3"));
                long staleBefore = System.currentTimeMillis() - TimeUnit.HOURS.toMillis(1);
                if (files != null) {
                    for (File file : files) if (file.lastModified() < staleBefore) file.delete();
                }

                HttpURLConnection request = (HttpURLConnection) new URI(url).toURL().openConnection();
                request.setConnectTimeout(5000);
                request.setReadTimeout(10000);
                request.setInstanceFollowRedirects(false);
                request.setUseCaches(false);
                request.setRequestProperty("Accept", "audio/mpeg");
                if (!deviceToken.isEmpty()) request.setRequestProperty("X-Device-Token", deviceToken);
                connection = request;
                if (cancelled || request.getResponseCode() != HttpURLConnection.HTTP_OK) return null;
                int expected = request.getContentLength();
                String contentType = request.getContentType();
                if (expected == 0 || expected > MAX_CACHED_SPEECH_BYTES || contentType == null
                        || !contentType.equalsIgnoreCase("audio/mpeg")) return null;
                temporary = File.createTempFile("voice-", ".mp3", directory);
                int copied = 0;
                try (InputStream input = request.getInputStream();
                     FileOutputStream output = new FileOutputStream(temporary)) {
                    byte[] chunk = new byte[8192];
                    int read;
                    while (!cancelled && SystemClock.elapsedRealtime() < deadline
                            && (read = input.read(chunk)) != -1) {
                        if (read > MAX_CACHED_SPEECH_BYTES - copied) return null;
                        output.write(chunk, 0, read);
                        copied += read;
                    }
                }
                if (cancelled || SystemClock.elapsedRealtime() >= deadline || copied == 0
                        || (expected > 0 && copied != expected)) return null;
                complete = true;
                return temporary;
            } catch (Exception ignored) {
                return null;
            } finally {
                if (!complete && temporary != null) temporary.delete();
                HttpURLConnection request = connection;
                connection = null;
                disconnect(request);
            }
        }
    }

    VoicePrefetch prefetchVoiceUrl(String url, String deviceToken, Runnable callback) {
        VoicePrefetch prefetch = new VoicePrefetch();
        prefetch.download = speechDownloads.submit(() -> {
            File file = prefetch.fetch(url, deviceToken);
            if (!ui.post(() -> prefetch.complete(file, callback)) && file != null) file.delete();
        });
        return prefetch;
    }

    private static void disconnect(HttpURLConnection connection) {
        if (connection != null) {
            try { connection.disconnect(); } catch (RuntimeException ignored) { }
        }
    }

    private static void disconnectInBackground(HttpURLConnection active) {
        if (active == null) return;
        // Closing the response stream may block; never do it on the UI thread.
        Thread thread = new Thread(() -> disconnect(active), "LX04-SpeechCancel");
        thread.setDaemon(true);
        thread.start();
    }

    private void cancelSpeechPrefetch() {
        cancelDownload(speechPrefetch);
        speechPrefetch = null;
        prefetchUrl = null;
    }

    private void cancelDownload(Future<?> download) {
        if (download == null) return;
        download.cancel(true);
        if (download instanceof Runnable) speechDownloads.remove((Runnable) download);
    }

    void close() {
        stopPlayback();
        cancelSpeechPrefetch();
        speechDownloads.shutdownNow();
        teacherDownloads.shutdownNow();
    }

    private static synchronized void pruneTtsCache(File dir, File keep) {
        if (dir == null || !dir.isDirectory()) return;
        File[] files = dir.listFiles((directory, name) -> name.startsWith("speech-")
                && (name.endsWith(".mp3") || name.endsWith(".wav")));
        if (files == null) return;
        long total = 0;
        for (File f : files) total += f.length();
        long limit = 25L * 1024L * 1024L;
        if (total <= limit) return;
        java.util.Arrays.sort(files, new java.util.Comparator<File>() {
            @Override public int compare(File a, File b) { return Long.compare(a.lastModified(), b.lastModified()); }
        });
        for (File f : files) {
            if (total <= limit * 8 / 10) break;
            if (f.equals(keep)) continue;
            long len = f.length();
            if (f.delete()) total -= len;
        }
    }

    public void playAsset(String assetName, String spokenText, final PlayCallback cb) {
        stopPlayback();
        try {
            File dir = new File(ctx.getCacheDir(), "asset_audio");
            if (!dir.exists() && !dir.mkdirs()) throw new Exception("无法准备本地音频目录");
            File out = new File(dir, new File(assetName).getName());
            try (InputStream input = ctx.getAssets().open(assetName); FileOutputStream output = new FileOutputStream(out)) {
                byte[] buffer = new byte[8192];
                int n;
                while ((n = input.read(buffer)) != -1) output.write(buffer, 0, n);
            }
            playUrl(out.getAbsolutePath(), spokenText, cb);
        } catch (Exception e) {
            if (cb != null) cb.onState(false, "本地音频播放失败：" + e.getMessage());
        }
    }

    public void playUrl(String url, String spokenText, final PlayCallback cb) {
        playUrl(url, spokenText, cb, null, false, false, true);
    }

    void playTeacherReply(String url, String spokenText, PlayCallback cb) {
        if (url != null && url.equals(pendingTeacherUrl) && isPlaybackPending()) return;
        playUrl(url, spokenText, cb, null, false, true, true);
    }

    void playVoiceUrl(String url, String spokenText, String deviceToken, PlayCallback cb) {
        java.util.Map<String, String> headers = new java.util.HashMap<>();
        if (!deviceToken.isEmpty()) headers.put("X-Device-Token", deviceToken);
        playUrl(url, spokenText, cb, headers, true, false, false);
    }

    void playVoiceFile(File file, String spokenText, PlayCallback cb) {
        playUrl(file.getAbsolutePath(), spokenText, cb, null, true, false, false);
    }

    private void playUrl(String url, String spokenText, final PlayCallback cb,
                         java.util.Map<String, String> voiceHeaders, boolean voice, boolean teacher,
                         boolean preferWav) {
        if (prefetchUrl != null && !prefetchUrl.equals(url)) cancelSpeechPrefetch();
        stopPlayback();
        playbackText = spokenText == null ? "" : spokenText;
        if (url == null || url.isEmpty()) {
            if (cb != null) cb.onState(false, "音频地址为空");
            return;
        }
        notifyPlaybackActive(true);
        pendingTeacherUrl = teacher ? url : null;
        String wavUrl = preferWav ? ttsFormatUrl(url, true) : null;
        boolean wav = wavUrl != null;
        File target = voice ? null : speechCacheFileFor(wav ? wavUrl : url, teacher, wav);
        if (target == null) {
            playFromSource(url, voiceHeaders, voice, cb);
        } else if (target.isFile() && target.length() > 0) {
            target.setLastModified(System.currentTimeMillis());
            playCachedSpeech(target, wav, cb);
        } else {
            long generation = playbackGeneration;
            SpeechDownload download = new SpeechDownload(teacher);
            speechDownload = download;
            String legacyUrl = wav ? ttsFormatUrl(url, false) : null;
            File legacy = speechCacheFileFor(legacyUrl, false, false);
            download.future = download.worker.submit(() -> {
                File ready = wav ? fetchTts(wavUrl, target, legacyUrl, legacy, download)
                        : fetchSpeech(url, target, download, teacher, null);
                ui.post(() -> {
                    if (generation != playbackGeneration) return;
                    if (wav && (ready == null || ready.equals(legacy))) {
                        SPEECH_LOG.warning(ready == null ? "Speech audio could not be downloaded"
                                : "WAV unavailable. Playing a complete local MP3");
                    }
                    if (ready == null && (teacher || wav)) {
                        stopPlayback();
                        if (cb != null) cb.onState(false, "音频未能完整下载");
                        return;
                    }
                    speechDownload = null;
                    if (ready != null) playCachedSpeech(ready, wav && target.equals(ready), cb);
                    else playFromSource(url, null, false, cb);
                });
            });
        }
    }

    boolean isPlaybackPending() {
        return speechDownload != null || preparingPlayback;
    }

    private void playCachedSpeech(File file, boolean pcm, PlayCallback cb) {
        if (!pcm) {
            playFromSource(file.getAbsolutePath(), null, false, cb);
            return;
        }
        long generation = playbackGeneration;
        preparingPlayback = true;
        LocalSpeechPcmPlayer pcmPlayer = new LocalSpeechPcmPlayer(file, new LocalSpeechPcmPlayer.Listener() {
            @Override public void onStarted() {
                ui.post(() -> {
                    if (generation != playbackGeneration || localSpeechPlayer == null) return;
                    preparingPlayback = false;
                    if (cb != null) cb.onState(true, null);
                });
            }

            @Override public void onFinished(boolean started, String error) {
                ui.post(() -> {
                    if (generation != playbackGeneration || localSpeechPlayer == null) return;
                    localSpeechPlayer = null;
                    localSpeechPaused = false;
                    preparingPlayback = false;
                    if (!started && error != null) {
                        SPEECH_LOG.warning("Local PCM did not start. Falling back to MediaPlayer with the same WAV");
                        playFromSource(file.getAbsolutePath(), null, false, cb);
                        return;
                    }
                    notifyPlaybackActive(false);
                    if (cb != null) cb.onState(false, error);
                });
            }
        });
        localSpeechPlayer = pcmPlayer;
        pcmPlayer.start();
    }

    private void playFromSource(String dataSource, java.util.Map<String, String> voiceHeaders,
                                boolean voice, PlayCallback cb) {
        try {
            preparingPlayback = true;
            player = new MediaPlayer();
            player.setAudioAttributes(new AudioAttributes.Builder()
                    .setUsage(voice ? AudioAttributes.USAGE_VOICE_COMMUNICATION : AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                    .build());
            if (voiceHeaders == null) player.setDataSource(dataSource);
            else player.setDataSource(ctx, android.net.Uri.parse(dataSource), voiceHeaders);
            player.setOnPreparedListener(new MediaPlayer.OnPreparedListener() {
                @Override
                public void onPrepared(MediaPlayer mp) {
                    if (mp != player) return;
                    preparingPlayback = false;
                    mp.start();
                    if (cb != null) cb.onState(true, null);
                }
            });
            player.setOnCompletionListener(new MediaPlayer.OnCompletionListener() {
                @Override
                public void onCompletion(MediaPlayer mp) {
                    if (mp != player) return;
                    musicPlayback = false; notifyPlaybackActive(false);
                    if (cb != null) cb.onState(false, null);
                }
            });
            player.setOnErrorListener(new MediaPlayer.OnErrorListener() {
                @Override
                public boolean onError(MediaPlayer mp, int what, int extra) {
                    if (mp != player) return true;
                    stopPlayback();
                    if (cb != null) cb.onState(false, "播放失败 (" + what + ")");
                    return true;
                }
            });
            player.prepareAsync();
        } catch (Exception e) {
            stopPlayback();
            if (cb != null) cb.onState(false, e.getMessage());
        }
    }

    public boolean togglePause() {
        if (localSpeechPlayer != null) {
            if (preparingPlayback) return false;
            localSpeechPaused = !localSpeechPaused;
            localSpeechPlayer.setPaused(localSpeechPaused);
            notifyPlaybackActive(!localSpeechPaused);
            return !localSpeechPaused;
        }
        if (player == null) return false;
        try {
            if (player.isPlaying()) {
                player.pause();
                notifyPlaybackActive(false);
                return false;
            } else {
                notifyPlaybackActive(true);
                player.start();
                return true;
            }
        } catch (Exception e) {
            return false;
        }
    }

    public boolean isPlaying() {
        if (localSpeechPlayer != null) return !preparingPlayback && !localSpeechPaused;
        try {
            return player != null && player.isPlaying();
        } catch (Exception e) {
            return false;
        }
    }

    public void stopPlayback() {
        playbackGeneration++; playbackText = ""; musicPlayback = false; pendingTeacherUrl = null;
        boolean hadPlayer = player != null || speechDownload != null || localSpeechPlayer != null;
        if (speechDownload != null) speechDownload.cancel();
        speechDownload = null;
        if (localSpeechPlayer != null) {
            localSpeechPlayer.stop();
            localSpeechPlayer = null;
        }
        localSpeechPaused = false;
        preparingPlayback = false;
        if (player != null) {
            try {
                if (player.isPlaying()) player.stop();
            } catch (Exception ignored) {
            }
            try {
                player.release();
            } catch (Exception ignored) {
            }
            player = null;
        }
        if (hadPlayer) {
            notifyPlaybackActive(false);
        }
    }

    public void playChime() {
        playToneWav("sfx_chime_v2.wav", new double[][]{
                {784.0, 784.0, 95, 0.55, 0.20, 0.0},
                {1046.5, 1046.5, 190, 0.62, 0.22, 0.0}
        });
    }

    /** A short, warm four-note phrase that resolves on C5 after a task is saved. */
    public void playTaskComplete() {
        playToneWav("sfx_task_complete_v1.wav", new double[][]{
                {392.00, 392.00, 105, 0.45, 0.22, 0.07},
                {523.25, 523.25, 110, 0.48, 0.17, 0.06},
                {659.25, 659.25, 130, 0.49, 0.15, 0.05},
                {523.25, 523.25, 240, 0.51, 0.19, 0.06}
        });
    }

    /** Crisp, happy ascending 3-note bell chime (C6 -> E6 -> G6) for correct answers. */
    public void playCorrect() {
        playToneWav("sfx_correct_v1.wav", new double[][]{
                {1046.5, 1046.5, 85, 0.58, 0.24, 0.0},
                {1318.5, 1318.5, 85, 0.62, 0.24, 0.0},
                {1568.0, 1568.0, 210, 0.68, 0.26, 0.0}
        });
    }

    /** Gentle, unmistakably low descending 2-note tone (D4 -> A3 glide) for wrong answers. */
    public void playWrong() {
        playToneWav("sfx_wrong_v1.wav", new double[][]{
                {293.7, 277.2, 130, 0.62, 0.32, 0.16},
                {233.1, 196.0, 240, 0.66, 0.34, 0.18}
        });
    }

    private void playToneWav(String fileName, double[][] notes) {
        try {
            File file = ensureToneWav(fileName, notes);
            if (file == null || !file.exists()) {
                fallbackBeep();
                return;
            }
            final MediaPlayer sfx = new MediaPlayer();
            sfx.setAudioAttributes(new AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                    .build());
            sfx.setDataSource(file.getAbsolutePath());
            sfx.setOnCompletionListener(new MediaPlayer.OnCompletionListener() {
                @Override public void onCompletion(MediaPlayer mp) {
                    try { mp.release(); } catch (Throwable ignored) { }
                }
            });
            sfx.setOnErrorListener(new MediaPlayer.OnErrorListener() {
                @Override public boolean onError(MediaPlayer mp, int what, int extra) {
                    try { mp.release(); } catch (Throwable ignored) { }
                    return true;
                }
            });
            sfx.setOnPreparedListener(new MediaPlayer.OnPreparedListener() {
                @Override public void onPrepared(MediaPlayer mp) {
                    try { mp.start(); } catch (Throwable ignored) {
                        try { mp.release(); } catch (Throwable ignored2) { }
                    }
                }
            });
            sfx.prepareAsync();
        } catch (Throwable ignored) {
            fallbackBeep();
        }
    }

    private File ensureToneWav(String fileName, double[][] notes) {
        File dir = ctx.getCacheDir();
        if (dir == null) return null;
        File out = new File(dir, fileName);
        if (out.exists() && out.length() > 100) return out;
        final int rate = 22050;
        final int gapSamples = rate * 18 / 1000;
        int totalSamples = 0;
        for (int n = 0; n < notes.length; n++) {
            totalSamples += (int) Math.round(rate * notes[n][2] / 1000.0);
            if (n + 1 < notes.length) totalSamples += gapSamples;
        }
        byte[] pcm = new byte[totalSamples * 2];
        int cursor = 0;
        for (int n = 0; n < notes.length; n++) {
            double fStart = notes[n][0];
            double fEnd = notes[n][1];
            int len = (int) Math.round(rate * notes[n][2] / 1000.0);
            double amp = notes[n][3];
            double h2 = notes[n][4];
            double h3 = notes[n][5];
            double phase = 0.0;
            int attack = Math.max(1, Math.min(len / 5, rate * 7 / 1000));
            for (int i = 0; i < len && cursor < totalSamples; i++) {
                double t = (double) i / (double) Math.max(1, len - 1);
                double freq = fStart + (fEnd - fStart) * t;
                phase += 2.0 * Math.PI * freq / rate;
                double env = i < attack ? ((double) i / attack) : Math.exp(-3.4 * t);
                if (i > len - attack) {
                    env *= (double) (len - i) / attack;
                }
                double wave = Math.sin(phase) + h2 * Math.sin(2.0 * phase) + h3 * Math.sin(3.0 * phase);
                double norm = 1.0 + h2 + h3;
                int sample = (int) Math.round((wave / norm) * amp * env * 30000.0);
                if (sample > 32767) sample = 32767;
                if (sample < -32768) sample = -32768;
                pcm[cursor * 2] = (byte) (sample & 0xff);
                pcm[cursor * 2 + 1] = (byte) ((sample >> 8) & 0xff);
                cursor++;
            }
            if (n + 1 < notes.length) {
                cursor = Math.min(totalSamples, cursor + gapSamples);
            }
        }
        writeWav(out, pcm, rate);
        return out;
    }

    private void fallbackBeep() {
        try {
            final ToneGenerator tg = new ToneGenerator(AudioManager.STREAM_MUSIC, 72);
            tg.startTone(ToneGenerator.TONE_PROP_ACK, 240);
            ui.postDelayed(new Runnable() {
                @Override
                public void run() {
                    try {
                        tg.release();
                    } catch (Throwable ignored) {
                    }
                }
            }, 400);
        } catch (Exception ignored) {
        }
    }

    private static void writeWav(File out, byte[] pcm, int sampleRate) {
        int totalDataLen = pcm.length + 36;
        int byteRate = sampleRate * 2;
        byte[] header = new byte[44];
        header[0] = 'R'; header[1] = 'I'; header[2] = 'F'; header[3] = 'F';
        header[4] = (byte) (totalDataLen & 0xff);
        header[5] = (byte) ((totalDataLen >> 8) & 0xff);
        header[6] = (byte) ((totalDataLen >> 16) & 0xff);
        header[7] = (byte) ((totalDataLen >> 24) & 0xff);
        header[8] = 'W'; header[9] = 'A'; header[10] = 'V'; header[11] = 'E';
        header[12] = 'f'; header[13] = 'm'; header[14] = 't'; header[15] = ' ';
        header[16] = 16; header[17] = 0; header[18] = 0; header[19] = 0;
        header[20] = 1; header[21] = 0; // PCM
        header[22] = 1; header[23] = 0; // Mono
        header[24] = (byte) (sampleRate & 0xff);
        header[25] = (byte) ((sampleRate >> 8) & 0xff);
        header[26] = (byte) ((sampleRate >> 16) & 0xff);
        header[27] = (byte) ((sampleRate >> 24) & 0xff);
        header[28] = (byte) (byteRate & 0xff);
        header[29] = (byte) ((byteRate >> 8) & 0xff);
        header[30] = (byte) ((byteRate >> 16) & 0xff);
        header[31] = (byte) ((byteRate >> 24) & 0xff);
        header[32] = 2; header[33] = 0; // block align
        header[34] = 16; header[35] = 0; // bits per sample
        header[36] = 'd'; header[37] = 'a'; header[38] = 't'; header[39] = 'a';
        header[40] = (byte) (pcm.length & 0xff);
        header[41] = (byte) ((pcm.length >> 8) & 0xff);
        header[42] = (byte) ((pcm.length >> 16) & 0xff);
        header[43] = (byte) ((pcm.length >> 24) & 0xff);
        try (FileOutputStream fos = new FileOutputStream(out)) {
            fos.write(header);
            fos.write(pcm);
        } catch (Exception ignored) {
        }
    }
}
