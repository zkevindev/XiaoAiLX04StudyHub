package com.lx04.study;

import android.content.Context;
import android.content.res.AssetManager;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.media.audiofx.AcousticEchoCanceler;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.os.SystemClock;
import android.util.Log;
import com.k2fsa.sherpa.onnx.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

/** One worker owns native models and capture, with explicit mic handoff and recovery. */
final class SherpaWakeWordEngine implements WakeWordEngine {
    private static final String TAG = "LX04-KWS";
    private static final int SAMPLE_RATE = 16000;
    private static final long COOLDOWN_MS = 2500L;
    private final Context ctx;
    private final Callback callback;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final Object lock = new Object();
    // Only the worker touches JNI objects; they are never released during decode.
    private KeywordSpotter spotter;
    private OnlineStream stream;
    private Thread workerThread;
    private volatile boolean enabled = true, released, micActive, openingMic, waitingForWake;
    private volatile boolean pausedByPlayback, pausedByRecording, pausedByLifecycle;
    private volatile String currentWakeWord = "小屁同学", currentWakePinyin = "xiao pi tong xue", currentKwsSpec = "";
    private volatile String playbackSpeech = "";
    private volatile boolean echoCancellationActive;
    private volatile String statusNote = "正在准备";
    private volatile boolean lastListening;
    private volatile long configVersion, lastAudioAt, lastSignalAt, peakAt, decodedSteps;
    private volatile int inputChannels, inputSource;
    private volatile double lastRms, recentPeakRms;
    private long lastTriggerMs = -COOLDOWN_MS;

    private static final String[] INITIALS = new String[]{
            "zh", "ch", "sh",
            "b", "p", "m", "f", "d", "t", "n", "l",
            "g", "k", "h", "j", "q", "x",
            "r", "z", "c", "s", "y", "w"
    };

    private static final Map<String, String> PRESETS = new HashMap<String, String>();
    static {
        PRESETS.put("小屁同学", "x iǎo p ì t óng x ué @小屁同学");
        PRESETS.put("小智老师", "x iǎo zh ì l ǎo sh ī @小智老师");
        PRESETS.put("小智同学", "x iǎo zh ì t óng x ué @小智同学");
        PRESETS.put("你好小智", "n ǐ h ǎo x iǎo zh ì @你好小智");
        PRESETS.put("小爱同学", "x iǎo ài t óng x ué @小爱同学");
        PRESETS.put("xiao pi tong xue", "x iǎo p ì t óng x ué @小屁同学");
        PRESETS.put("xiao zhi lao shi", "x iǎo zh ì l ǎo sh ī @小智老师");
        PRESETS.put("xiao zhi tong xue", "x iǎo zh ì t óng x ué @小智同学");
    }

    SherpaWakeWordEngine(Context context, Callback callback) {
        this.ctx = context.getApplicationContext(); this.callback = callback;
    }
    @Override
    public void configureAndStart(String word, String pinyin, boolean on) {
        synchronized (lock) {
            if (released) return;
            String w = word == null || word.trim().isEmpty() ? "小屁同学" : word.trim();
            String p = pinyin == null ? "" : pinyin.trim();
            if (!w.equals(currentWakeWord) || !p.equals(currentWakePinyin)) configVersion++;
            currentWakeWord = w; currentWakePinyin = p; enabled = on;
            if (workerThread == null) {
                workerThread = new Thread(new Runnable() { @Override public void run() { workerLoop(); } }, "LX04-KWS");
                workerThread.start();
            }
            lock.notifyAll();
        }
    }
    private void signal() { synchronized (lock) { lock.notifyAll(); } }
    @Override
    public void setPausedByLifecycle(boolean paused) {
        pausedByLifecycle = paused; if (paused) waitingForWake = false; signal();
    }
    @Override
    public void setPlaybackSpeech(String text) { playbackSpeech = text == null ? "" : text; signal(); }
    @Override
    public void setPausedByPlayback(boolean paused) { pausedByPlayback = paused; signal(); }
    @Override
    public void setPausedByRecording(boolean paused) { pausedByRecording = paused; waitingForWake = false; signal(); }
    @Override
    public void pauseForRecordingSync() {
        pausedByRecording = true; waitingForWake = false;
        long deadline = SystemClock.elapsedRealtime() + 900;
        synchronized (lock) {
            lock.notifyAll();
            while ((micActive || openingMic) && !released) {
                long remaining = deadline - SystemClock.elapsedRealtime();
                if (remaining <= 0) break;
                try { lock.wait(remaining); } catch (InterruptedException e) { Thread.currentThread().interrupt(); break; }
            }
        }
    }
    @Override
    public void cancelPendingWake() { waitingForWake = false; signal(); }
    @Override
    public void restart() { synchronized (lock) { configVersion++; waitingForWake = false; lock.notifyAll(); } }
    @Override
    public void release() { released = true; waitingForWake = false; signal(); }
    private boolean paused() { return pausedByLifecycle || playbackMayWakeItself() || pausedByRecording || waitingForWake; }
    private boolean playbackMayWakeItself() {
        return pausedByPlayback && !currentWakeWord.isEmpty()
                && playbackSpeech.replaceAll("[^\\p{L}\\p{N}]", "").contains(currentWakeWord.replaceAll("[^\\p{L}\\p{N}]", ""));
    }
    private String pauseNote() {
        if (!enabled) return "已关闭";
        if (pausedByLifecycle) return "桌面休眠，已暂停";
        if (pausedByRecording || waitingForWake) return "正在接收提问";
        return "正在播报唤醒词，防止误唤醒";
    }
    private void waitControl(long millis) {
        synchronized (lock) {
            if (!released) try { lock.wait(millis); } catch (InterruptedException e) { Thread.currentThread().interrupt(); released = true; }
        }
    }
    private void workerLoop() {
        Process.setThreadPriority(Process.THREAD_PRIORITY_BACKGROUND);
        long loadedVersion = -1;
        try {
            while (!released) {
                if (!enabled || paused()) { notifyState(false, pauseNote()); waitControl(1000); continue; }
                long version; String word, pinyin;
                synchronized (lock) { version = configVersion; word = currentWakeWord; pinyin = currentWakePinyin; }
                if (loadedVersion != version || spotter == null || stream == null) {
                    releaseSpotter(); notifyState(false, "正在准备唤醒");
                    if (!initSpotter(word, pinyin)) {
                        releaseSpotter(); notifyState(false, "唤醒准备失败，正在重试"); waitControl(2000); continue;
                    }
                    loadedVersion = version;
                }
                if (paused() || !enabled || version != configVersion) continue;
                try {
                    final String hit = capture(version);
                    if (hit != null) ui.post(new Runnable() { @Override public void run() {
                        if (released || pausedByLifecycle || !enabled) { waitingForWake = false; signal(); return; }
                        if (callback != null) callback.onWakeDetected(hit);
                        else { waitingForWake = false; signal(); }
                    } });
                } catch (Throwable error) {
                    Log.e(TAG, "Wake capture failed; retrying", error);
                    notifyState(false, "麦克风暂不可用，正在重试"); waitControl(1000);
                }
            }
        } finally { releaseSpotter(); }
    }
    private static final class MicInput {
        final AudioRecord record; final int channels, source; final AcousticEchoCanceler echo;
        MicInput(AudioRecord record, int channels, int source, AcousticEchoCanceler echo) {
            this.record = record; this.channels = channels; this.source = source; this.echo = echo;
        }
    }
    private MicInput openMic() {
        // LX04's mono HAL reports 16 kHz but returns ~32k samples/s (verified after warm-up).
        // Stereo has the correct frame clock. Keep the left channel without mixing channels.
        for (int[] mode : new int[][]{{MediaRecorder.AudioSource.VOICE_RECOGNITION, 2}, {MediaRecorder.AudioSource.MIC, 2},
                {MediaRecorder.AudioSource.VOICE_RECOGNITION, 1}, {MediaRecorder.AudioSource.MIC, 1}}) {
            int source = mode[0], channels = mode[1];
            int channelMask = channels == 2 ? AudioFormat.CHANNEL_IN_STEREO : AudioFormat.CHANNEL_IN_MONO;
            int buffer = Math.max(6400 * channels, AudioRecord.getMinBufferSize(SAMPLE_RATE, channelMask, AudioFormat.ENCODING_PCM_16BIT));
            AudioRecord record = null;
            try {
                record = new AudioRecord(source, SAMPLE_RATE, channelMask, AudioFormat.ENCODING_PCM_16BIT, buffer);
                if (record.getState() == AudioRecord.STATE_INITIALIZED) {
                    record.startRecording();
                    if (record.getRecordingState() == AudioRecord.RECORDSTATE_RECORDING) {
                        AcousticEchoCanceler echo = null;
                        try {
                            if (AcousticEchoCanceler.isAvailable()) {
                                echo = AcousticEchoCanceler.create(record.getAudioSessionId());
                                if (echo != null && (echo.setEnabled(true) != 0 || !echo.getEnabled())) { echo.release(); echo = null; }
                            }
                        } catch (Throwable ignored) { if (echo != null) try { echo.release(); } catch (Throwable ignoredRelease) { } echo = null; }
                        return new MicInput(record, channels, source, echo);
                    }
                }
            } catch (Exception e) { Log.w(TAG, "Audio source unavailable", e); }
            if (record != null) { try { record.release(); } catch (Exception ignored) { } }
        }
        throw new IllegalStateException("No microphone source available");
    }
    private String capture(long version) throws Exception {
        AudioRecord record = null; AcousticEchoCanceler echo = null;
        synchronized (lock) {
            if (released || !enabled || paused() || version != configVersion) return null;
            openingMic = true;
        }
        try {
            MicInput input = openMic(); record = input.record; echo = input.echo;
            echoCancellationActive = echo != null; inputChannels = input.channels; inputSource = input.source;
            micActive = true; openingMic = false;
            spotter.reset(stream); notifyState(true, "聆听中");
            short[] samples = new short[1600 * input.channels]; long lastData = SystemClock.elapsedRealtime();
            long started = lastData, frames = 0, nextLog = lastData + 5000; int channelCursor = 0;
            Log.i(TAG, "Capture started source=" + input.source + " channels=" + input.channels + " aec=" + echoCancellationActive);
            while (!released && enabled && !paused() && version == configVersion) {
                int n = record.read(samples, 0, samples.length, AudioRecord.READ_NON_BLOCKING);
                if (n < 0) throw new IOException("Audio read failed: " + n);
                if (n == 0) {
                    if (SystemClock.elapsedRealtime() - lastData > 5000) throw new IOException("No microphone frames");
                    Thread.sleep(20); continue;
                }
                lastData = SystemClock.elapsedRealtime(); lastAudioAt = lastData;
                float[] values = new float[(n + input.channels - 1) / input.channels];
                int count = 0; long squares = 0;
                for (int i = 0; i < n; i++) {
                    if (channelCursor == 0) { values[count++] = samples[i] / 32768f; squares += (long)samples[i] * samples[i]; }
                    channelCursor = (channelCursor + 1) % input.channels;
                }
                if (count == 0) continue;
                if (count != values.length) values = Arrays.copyOf(values, count);
                lastRms = Math.sqrt(squares / (double)count); frames += count;
                if (lastRms > 50) lastSignalAt = lastData;
                if (lastData - peakAt > 2000 || lastRms >= recentPeakRms) { recentPeakRms = lastRms; peakAt = lastData; }
                stream.acceptWaveform(values, SAMPLE_RATE);
                // A hit is transient: the next decode can clear it. Inspect every decode immediately.
                while (!released && !paused() && spotter.isReady(stream)) {
                    spotter.decode(stream); decodedSteps++;
                    KeywordSpotterResult result = spotter.getResult(stream);
                    if (result != null && result.getKeyword() != null && !result.getKeyword().trim().isEmpty()) {
                        String hit = result.getKeyword().trim(); spotter.reset(stream);
                        long now = SystemClock.elapsedRealtime();
                        if (now - lastTriggerMs >= COOLDOWN_MS && !paused() && !released) {
                            Log.i(TAG, "Wake detected: " + hit);
                            lastTriggerMs = now; waitingForWake = true; return hit;
                        }
                    }
                }
                if (lastData >= nextLog) {
                    Log.i(TAG, "Capture stats source=" + input.source + " channels=" + input.channels
                            + " samples_per_second=" + (frames * 1000 / Math.max(1, lastData - started))
                            + " rms=" + (int)lastRms + " peak_rms=" + (int)recentPeakRms + " decodes=" + decodedSteps);
                    nextLog = lastData + 5000;
                }
            }
            return null;
        } finally {
            if (echo != null) try { echo.release(); } catch (Throwable ignored) { }
            echoCancellationActive = false;
            if (record != null) {
                try { record.stop(); } catch (Exception ignored) { }
                try { record.release(); } catch (Exception ignored) { }
            }
            synchronized (lock) { micActive = false; openingMic = false; lock.notifyAll(); }
        }
    }
    private void releaseSpotter() {
        if (stream != null) { try { stream.release(); } catch (Throwable ignored) { } stream = null; }
        if (spotter != null) { try { spotter.release(); } catch (Throwable ignored) { } spotter = null; }
    }
    private void notifyState(final boolean listening, final String note) {
        if (lastListening == listening && note.equals(statusNote)) return;
        lastListening = listening; statusNote = note;
        if (callback != null) ui.post(new Runnable() { @Override public void run() {
            if (!released) callback.onStateChanged(listening, note);
        } });
    }
    @Override
    public String diagnosticText() {
        long now = SystemClock.elapsedRealtime();
        boolean recent = micActive && now - lastAudioAt < 1500;
        return "唤醒词：" + currentWakeWord + "\n监听状态：" + statusNote
                + "\n声音输入：" + (recent ? (now - lastSignalAt < 2000 ? "有声音" : "很安静") : "暂未采集")
                + "\n音量：" + (int)lastRms + " · 近两秒峰值：" + (now - peakAt < 2000 ? (int)recentPeakRms : 0)
                + "\n输入：" + inputChannels + " 通道 · 已处理 " + decodedSteps + " 步"
                + "\n播报时可呼叫打断；录音和夜间大时钟期间暂停。"
                + "\n回声消除：" + (echoCancellationActive ? "已启用" : "设备未启用")
                + "\n若播报内容含唤醒词，该段暂时暂停监听以免自唤醒。";
    }

    private boolean initSpotter(String wakeWord, String wakePinyin) {
        try {
            File kwsDir = new File(ctx.getFilesDir(), "kws");
            if (!kwsDir.exists()) kwsDir.mkdirs();

            copyAssetIfMissing("kws/encoder.int8.onnx", new File(kwsDir, "encoder.int8.onnx"));
            copyAssetIfMissing("kws/decoder.int8.onnx", new File(kwsDir, "decoder.int8.onnx"));
            copyAssetIfMissing("kws/joiner.int8.onnx", new File(kwsDir, "joiner.int8.onnx"));
            File tokensFile = new File(kwsDir, "tokens.txt");
            copyAssetIfMissing("kws/tokens.txt", tokensFile);

            Set<String> validTokens = loadTokenSet(tokensFile);
            String kwsLine = buildKwsLine(wakeWord, wakePinyin, validTokens);
            currentKwsSpec = kwsLine;

            File kwFile = new File(kwsDir, "keywords.txt");
            try (FileOutputStream fos = new FileOutputStream(kwFile)) {
                fos.write((kwsLine + "\n").getBytes(StandardCharsets.UTF_8));
            }
            Log.i(TAG, "Initializing Sherpa-ONNX KWS with keywords: " + kwsLine);

            OnlineTransducerModelConfig transducer = new OnlineTransducerModelConfig();
            transducer.setEncoder(new File(kwsDir, "encoder.int8.onnx").getAbsolutePath());
            transducer.setDecoder(new File(kwsDir, "decoder.int8.onnx").getAbsolutePath());
            transducer.setJoiner(new File(kwsDir, "joiner.int8.onnx").getAbsolutePath());

            OnlineModelConfig modelCfg = new OnlineModelConfig();
            modelCfg.setTransducer(transducer);
            modelCfg.setTokens(tokensFile.getAbsolutePath());
            modelCfg.setNumThreads(1);
            modelCfg.setDebug(false);
            modelCfg.setProvider("cpu");

            FeatureConfig featCfg = new FeatureConfig();
            featCfg.setSampleRate(SAMPLE_RATE);
            featCfg.setFeatureDim(80);

            KeywordSpotterConfig cfg = new KeywordSpotterConfig();
            cfg.setFeatConfig(featCfg);
            cfg.setModelConfig(modelCfg);
            cfg.setMaxActivePaths(4);
            cfg.setKeywordsFile(kwFile.getAbsolutePath());
            cfg.setKeywordsScore(1.5f);
            cfg.setKeywordsThreshold(0.25f);
            cfg.setNumTrailingBlanks(2);

            spotter = new KeywordSpotter(null, cfg);
            stream = spotter.createStream("");
            Log.i(TAG, "Sherpa-ONNX KWS initialized successfully!");
            return true;
        } catch (Throwable t) {
            Log.e(TAG, "Failed to initialize Sherpa-ONNX KWS", t);
            return false;
        }
    }

    private void copyAssetIfMissing(String assetPath, File dst) throws Exception {
        if (dst.exists() && dst.length() > 0) return;
        AssetManager am = ctx.getAssets();
        try (InputStream is = am.open(assetPath);
             FileOutputStream fos = new FileOutputStream(dst)) {
            byte[] buf = new byte[16384];
            int n;
            while ((n = is.read(buf)) > 0) {
                fos.write(buf, 0, n);
            }
        }
    }

    private static Set<String> loadTokenSet(File tokensFile) {
        Set<String> set = new HashSet<String>();
        try (BufferedReader br = new BufferedReader(new FileReader(tokensFile))) {
            String line;
            while ((line = br.readLine()) != null) {
                int sp = line.indexOf(' ');
                if (sp > 0) {
                    set.add(line.substring(0, sp).trim());
                }
            }
        } catch (Exception ignored) {
        }
        return set;
    }

    /**
     * Converts (wakeWord, wakePinyin) into a valid tokens.txt keyword line for Sherpa-ONNX KWS.
     */
    public static String buildKwsLine(String wakeWord, String wakePinyin, Set<String> validTokens) {
        if (PRESETS.containsKey(wakeWord)) {
            return PRESETS.get(wakeWord);
        }
        String normPy = wakePinyin == null ? "" : wakePinyin.trim().toLowerCase().replaceAll("\\s+", " ");
        if (PRESETS.containsKey(normPy)) {
            return PRESETS.get(normPy);
        }

        // If parent already supplied accented/tokenized pinyin (e.g. "x iǎo p ì t óng x ué" or "xiǎo pì tóng xué")
        if (!normPy.isEmpty()) {
            StringBuilder sb = new StringBuilder();
            String[] parts = normPy.split(" ");
            boolean allOk = true;
            for (String rawPart : parts) {
                if (rawPart.isEmpty()) continue;
                if (validTokens.contains(rawPart)) {
                    if (sb.length() > 0) sb.append(' ');
                    sb.append(rawPart);
                    continue;
                }
                String accented = applyNumberedTone(rawPart);
                String split = splitInitialFinal(accented, validTokens);
                if (split != null) {
                    if (sb.length() > 0) sb.append(' ');
                    sb.append(split);
                } else {
                    allOk = false;
                    break;
                }
            }
            if (allOk && sb.length() > 0) {
                return sb.toString() + " @" + wakeWord;
            }
        }
        // Safe fallback to "小屁同学"
        return "x iǎo p ì t óng x ué @" + wakeWord;
    }

    private static String splitInitialFinal(String syl, Set<String> validTokens) {
        if (validTokens.contains(syl)) return syl;
        for (String init : INITIALS) {
            if (syl.startsWith(init) && syl.length() > init.length()) {
                String fin = syl.substring(init.length());
                if (validTokens.contains(init) && validTokens.contains(fin)) {
                    return init + " " + fin;
                }
                // Try tone-1..4 fallback if unaccented final was given
                for (int t = 1; t <= 4; t++) {
                    String tf = applyToneMark(fin, t);
                    if (validTokens.contains(init) && validTokens.contains(tf)) {
                        return init + " " + tf;
                    }
                }
            }
        }
        for (int t = 1; t <= 4; t++) {
            String tf = applyToneMark(syl, t);
            if (validTokens.contains(tf)) return tf;
        }
        return null;
    }

    private static String applyNumberedTone(String syl) {
        if (syl.length() < 2) return syl;
        char last = syl.charAt(syl.length() - 1);
        if (last >= '1' && last <= '4') {
            return applyToneMark(syl.substring(0, syl.length() - 1), last - '0');
        }
        return syl;
    }

    private static String applyToneMark(String s, int tone) {
        if (tone < 1 || tone > 4) return s;
        String[] vowels = new String[]{"a", "e", "o", "u", "i", "ü"};
        String[][] marks = new String[][]{
                {"ā", "á", "ǎ", "à"},
                {"ē", "é", "ě", "è"},
                {"ō", "ó", "ǒ", "ò"},
                {"ū", "ú", "ǔ", "ù"},
                {"ī", "í", "ǐ", "ì"},
                {"ǖ", "ǘ", "ǚ", "ǜ"}
        };
        if (s.contains("iu")) {
            return s.replace("u", marks[3][tone - 1]);
        }
        if (s.contains("ui")) {
            return s.replace("i", marks[4][tone - 1]);
        }
        for (int idx = 0; idx < vowels.length; idx++) {
            if (s.contains(vowels[idx])) {
                return s.replaceFirst(vowels[idx], marks[idx][tone - 1]);
            }
        }
        return s;
    }
}
