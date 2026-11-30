package com.lx04.study;

import android.content.Context;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.media.audiofx.AcousticEchoCanceler;
import android.os.Handler;
import android.os.Looper;
import android.os.Process;
import android.os.SystemClock;
import android.util.Log;

import org.json.JSONObject;

import java.io.File;
import java.net.URI;
import java.util.ArrayDeque;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.function.Consumer;

/** One explicit Voice conversation. UI state and playback are confined to the main thread. */
final class VoiceSession {
    interface Listener {
        void status(String text, boolean canInterrupt);
        void audioInput(String description);
        void audioLevel(int level);
        void canFinishInput(boolean enabled);
        void speechStarted();
        void caption(boolean assistant, String text, boolean partial);
        void finished(String text);
    }

    private static final int RATE = 16000;
    private static final int FRAME_SAMPLES = RATE / 50;
    private static final int MAX_QUEUED_SEGMENTS = 64;
    private static final long PREPARE_TIMEOUT_MS = 15000;
    private static final String TIMING_TAG = "LX04-VoiceLatency";

    private final AudioHelper audio;
    private final WakeWordEngine wake;
    private final ApiClient api;
    private final String profileQuery;
    private final String pet;
    private final Listener listener;
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final VoiceSocket socket = new VoiceSocket();
    private final ArrayBlockingQueue<String> controls = new ArrayBlockingQueue<>(8);
    private volatile boolean closing, listening, muted;
    private volatile String micError = "";
    private final Object playerLock = new Object();
    private VoiceStreamPlayer player;
    private int streamID;
    private String streamEndMessage = "";
    private volatile VoiceBargeIn.Playback monitoredReply;
    private volatile boolean resumeBargeIn;
    private boolean ready;
    private boolean canFinishInput, userCaptionSeen, assistantCaptionSeen;
    private volatile boolean interrupting;
    private int playback;
    private Runnable prepareTimeout;
    private final ArrayDeque<JSONObject> segments = new ArrayDeque<>();
    private AudioHelper.VoicePrefetch segmentPrefetch;
    private File playingSegmentFile;
    private int segmentNumber;
    private boolean segmentStream, segmentPlaying, segmentEnded;
    private String segmentError = "", listenStatus = "";

    VoiceSession(Context context, WakeWordEngine wake, ApiClient api,
                 String profileQuery, String pet, Listener listener) {
        this.audio = new AudioHelper(context);
        this.wake = wake;
        this.api = api;
        this.profileQuery = profileQuery;
        this.pet = pet;
        this.listener = listener;
    }

    void start() {
        new Thread(this::run, "LX04-VoiceSocket").start();
    }

    void end() {
        closing = true;
        listening = false;
        stopReply();
        socket.close();
    }

    void interrupt() {
        interrupt(false);
    }

    private void interrupt(boolean spoken) {
        if (!ready || closing || interrupting) return;
        resumeBargeIn = spoken;
        listening = false;
        interrupting = true;
        stopReply();
        listener.status("正在打断…", false);
        if (spoken) Log.i(TIMING_TAG, "spoken_interrupt_requested");
        control("interrupt");
    }

    void mute(boolean value) {
        if (!ready || closing || muted == value) return;
        muted = value;
        if (value) resumeBargeIn = false;
        if (listening) showListening();
        control(value ? "mute" : "unmute");
    }

    void finishInput() {
        if (!ready || closing || muted || !canFinishInput) return;
        setCanFinishInput(false);
        resumeBargeIn = false;
        listening = false;
        listener.status("正在提交…", false);
        Log.d(TIMING_TAG, "manual_commit_requested");
        control("commit");
    }

    private void setCanFinishInput(boolean enabled) {
        canFinishInput = enabled;
        listener.canFinishInput(enabled);
    }

    private void stopReply() {
        segments.clear();
        segmentStream = segmentPlaying = segmentEnded = false;
        segmentNumber = 0;
        segmentError = listenStatus = "";
        stopVoiceAudio();
        synchronized (playerLock) {
            if (player != null) player.cancel();
            player = null;
        }
    }

    private void stopVoiceAudio() {
        monitoredReply = null;
        playback++;
        if (prepareTimeout != null) { ui.removeCallbacks(prepareTimeout); prepareTimeout = null; }
        audio.stopPlayback();
        deletePlayingSegmentFile();
        if (segmentPrefetch != null) {
            segmentPrefetch.cancel();
            segmentPrefetch = null;
        }
    }

    private void deletePlayingSegmentFile() {
        if (playingSegmentFile != null) {
            playingSegmentFile.delete();
            playingSegmentFile = null;
        }
    }

    private void control(String type) {
        if (!controls.offer(type)) socket.close();
    }

    private void run() {
        Thread mic = null;
        String endMessage = "连接已断开，点「开始对话」重试";
        try {
            URI url = new URI(api.getBaseUrl() + "/api/v1/ws/voice?" + profileQuery + "&pet=" + pet
                    + "&cascade_stream=1&cascade_pcm=1");
            socket.connect(url, api.getDeviceToken());
            VoiceSocket.Message first = socket.receive();
            if (first == null || first.pcm || !"ready".equals(new JSONObject(first.text()).optString("type"))) {
                throw new java.io.IOException("Voice session did not start");
            }
            if (!closing) {
                mic = new Thread(this::record, "LX04-VoiceMic");
                mic.start();
                VoiceSocket.Message message;
                while (!closing && (message = socket.receive()) != null) {
                    if (message.pcm) {
                        VoiceStreamPlayer current;
                        synchronized (playerLock) { current = player; }
                        if (message.data.length > 1920 || message.data.length % 2 != 0) {
                            throw new java.io.IOException("Invalid output PCM");
                        }
                        if (current != null) current.offer(message.data);
                    } else {
                        JSONObject event = new JSONObject(message.text());
                        String type = event.optString("type");
                        if ("stream_start".equals(type) && !"mp3_segments".equals(event.optString("audio_format"))) {
                            startStream();
                        } else if ("stream_end".equals(type)) {
                            synchronized (playerLock) {
                                if (player != null) {
                                    streamEndMessage = event.optString("text");
                                    player.finish();
                                }
                            }
                            ui.post(() -> receive(event));
                        } else ui.post(() -> receive(event));
                    }
                }
            }
        } catch (VoiceSocket.HandshakeException e) {
            if (e.status == 401) endMessage = "设备认证失败，请检查连接设置";
            if (e.status == 404) endMessage = "服务器尚未启用实时语音";
            if (e.status == 503) endMessage = "语音服务不可用，请检查后端语音配置";
        } catch (Exception ignored) {
        } finally {
            socket.close();
            boolean ended = closing;
            closing = true;
            if (mic != null) {
                try { mic.join(); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
            }
            final String result = ended ? "对话已结束" : micError.isEmpty() ? endMessage : micError;
            ui.post(() -> {
                stopReply();
                audio.close();
                listener.finished(result);
            });
        }
    }

    private void record() {
        VoiceInput input = null;
        boolean active = false;
        try {
            Process.setThreadPriority(Process.THREAD_PRIORITY_AUDIO);
            if (wake != null) wake.pauseForRecordingSync();
            if (closing) return;
            input = VoiceInput.open();
            if (input == null) {
                micError = "麦克风初始化失败，请检查录音权限和设备占用";
                return;
            }
            final String inputRoute = input.description();
            boolean canMonitor = input.canMonitorPlayback();
            final String diagnostics = inputRoute + (canMonitor ? " · 开口打断待检测" : " · 按钮打断");
            ui.post(() -> {
                if (closing) return;
                ready = true;
                listening = true;
                listener.audioInput(diagnostics);
                showListening();
            });

            byte[] pcm = new byte[FRAME_SAMPLES * 2];
            int offset = 0;
            long lastRead = 0;
            long nextLevel = 0;
            int peakLevel = 0;
            VoiceBargeIn.Playback echoReply = null;
            VoiceBargeIn bargeIn = new VoiceBargeIn(pcm.length);
            while (!closing) {
                String command;
                while ((command = controls.poll()) != null) {
                    if ("mute".equals(command) && active) {
                        input.stop();
                        active = false;
                        offset = 0;
                    }
                    socket.sendControl(command);
                }
                VoiceBargeIn.Playback monitored = monitoredReply;
                boolean waitingToResume = !listening && resumeBargeIn && !muted;
                boolean monitoring = !listening && !muted && monitored != null && canMonitor;
                if (!monitoring && !waitingToResume) {
                    input.releaseEcho();
                    echoReply = null;
                }
                if (monitoring && echoReply != monitored) {
                    echoReply = monitored;
                    if (input.startEcho()) {
                        Log.d(TIMING_TAG, "playback_aec_ready");
                        ui.post(() -> listener.audioInput(inputRoute + " · AEC 已启用，可开口打断"));
                    } else {
                        canMonitor = monitoring = false;
                        reportManualInterrupt(inputRoute);
                    }
                }
                if ((!listening && !monitoring && !resumeBargeIn) || muted) {
                    bargeIn.reset();
                    if (active) {
                        input.stop();
                        active = false;
                        offset = 0;
                        ui.post(() -> listener.audioLevel(0));
                    }
                    Thread.sleep(10);
                    continue;
                }
                if (!active) {
                    try {
                        input.start();
                    } catch (RuntimeException error) {
                        if (!monitoring) throw error;
                        input.releaseEcho();
                        canMonitor = false;
                        reportManualInterrupt(inputRoute);
                        continue;
                    }
                    active = true;
                    lastRead = SystemClock.elapsedRealtime();
                }
                int read = input.read(pcm, offset);
                if (read < 0 || (read == 0 && SystemClock.elapsedRealtime() - lastRead > 1500)) {
                    if (monitoring) {
                        input.releaseEcho();
                        input.stop();
                        active = false;
                        offset = 0;
                        canMonitor = false;
                        reportManualInterrupt(inputRoute);
                        continue;
                    }
                    micError = "麦克风未返回音频，请重新开始对话";
                    return;
                }
                if (read == 0) {
                    Thread.sleep(8);
                    continue;
                }
                lastRead = SystemClock.elapsedRealtime();
                offset += read;
                if (offset == pcm.length) {
                    if (!muted && !closing) {
                        double rms = signalRMS(pcm);
                        if (listening) {
                            if (resumeBargeIn) {
                                for (byte[] buffered : bargeIn.drain()) socket.sendPCM(buffered);
                            }
                            bargeIn.reset();
                            socket.sendPCM(pcm);
                        } else if (resumeBargeIn) {
                            bargeIn.remember(pcm);
                        } else if (monitoring && monitoredReply == monitored && bargeIn.accept(monitored, pcm, rms)) {
                            ui.post(() -> {
                                if (!muted && !listening && monitoredReply == monitored) interrupt(true);
                            });
                        }
                        peakLevel = Math.max(peakLevel, (int) Math.min(100, Math.round(rms / 10)));
                        if (lastRead >= nextLevel) {
                            int level = peakLevel;
                            ui.post(() -> { if (!closing) listener.audioLevel(level); });
                            nextLevel = lastRead + 300;
                            peakLevel = 0;
                        }
                    }
                    offset = 0;
                }
            }
        } catch (java.io.IOException ignored) {
            // Socket failure is reported by the reader once the connection closes.
        } catch (Exception e) {
            if (!closing) micError = "麦克风工作异常，请重新开始对话";
        } finally {
            if (input != null) input.close();
            socket.close();
        }
    }

    private void reportManualInterrupt(String inputRoute) {
        Log.d(TIMING_TAG, "playback_aec_unavailable");
        ui.post(() -> listener.audioInput(inputRoute + " · 按钮打断"));
    }

    private void receive(JSONObject event) {
        if (closing) return;
        String type = event.optString("type");
        if (interrupting && !"interrupted".equals(type)) return;
        switch (type) {
            case "interrupted":
                interrupting = false;
                listening = true;
                showListening();
                break;
            case "listening":
                listening = true;
                if (listenStatus.isEmpty() || muted) showListening();
                else {
                    setCanFinishInput(false);
                    listener.status(listenStatus, false);
                }
                listenStatus = "";
                break;
            case "speech_started":
                if (!muted) {
                    userCaptionSeen = assistantCaptionSeen = false;
                    Log.d(TIMING_TAG, "speech_started");
                    listener.speechStarted();
                    setCanFinishInput(true);
                    listener.status("正在听你说…", false);
                }
                break;
            case "processing":
                listening = false;
                resumeBargeIn = false;
                setCanFinishInput(false);
                Log.i(TIMING_TAG, "input_closed");
                listener.status("正在组织回复…", true);
                break;
            case "transcript":
                showCaption(false, event.optString("text"), false);
                break;
            case "assistant_transcript":
                showCaption(true, event.optString("text"), false);
                break;
            case "caption_partial":
                showCaption("assistant".equals(event.optString("role")), event.optString("text"), true);
                break;
            case "reply":
                showCaption(true, event.optString("text"), false);
                play(event.optString("audio_url"), event.optString("text"));
                break;
            case "stream_start":
                stopReply();
                segmentStream = true;
                listener.status("准备播报…", true);
                break;
            case "audio_segment":
                if (segmentStream && !segmentEnded && segmentError.isEmpty()) {
                    if (segments.size() >= MAX_QUEUED_SEGMENTS) {
                        failSegments("语音播放积压，已保留字幕");
                    } else {
                        segments.addLast(event);
                        if (segmentPlaying) prefetchNextSegment();
                        else playNextSegment();
                    }
                }
                break;
            case "stream_end":
                if (segmentStream) {
                    segmentEnded = true;
                    finishSegmentsIfDrained(event.optString("text"));
                }
                break;
            case "turn_error":
                stopReply();
                listening = true;
                setCanFinishInput(false);
                listener.status(muted ? "麦克风已静音" : event.optString("text"), false);
                break;
            default:
                socket.close();
        }
    }

    private void showListening() {
        setCanFinishInput(false);
        listener.status(muted ? "麦克风已静音" : "正在听，可以开口说话", false);
    }

    private void showCaption(boolean assistant, String text, boolean partial) {
        if (!text.isEmpty()) {
            if (assistant && !assistantCaptionSeen) {
                Log.d(TIMING_TAG, "first_assistant_caption");
                assistantCaptionSeen = true;
            } else if (!assistant && !userCaptionSeen) {
                Log.d(TIMING_TAG, "first_user_caption");
                userCaptionSeen = true;
            }
        }
        listener.caption(assistant, text, partial);
    }

    private static double signalRMS(byte[] pcm) {
        long energy = 0;
        for (int i = 0; i < pcm.length; i += 2) {
            short sample = (short) ((pcm[i] & 0xff) | (pcm[i + 1] << 8));
            energy += (long) sample * sample;
        }
        return Math.sqrt(energy / (pcm.length / 2.0));
    }

    private void startStream() {
        synchronized (playerLock) {
            if (closing || interrupting || player != null) return;
            int id = ++streamID;
            streamEndMessage = "";
            player = new VoiceStreamPlayer(() -> ui.post(() -> {
                synchronized (playerLock) {
                    if (player == null || streamID != id || closing || interrupting) return;
                }
                monitoredReply = new VoiceBargeIn.Playback(false);
                Log.i(TIMING_TAG, "pcm_playback_started");
            }), ok -> ui.post(() -> {
                if (closing || interrupting) return;
                String endMessage;
                synchronized (playerLock) {
                    if (player == null || streamID != id) return;
                    player = null;
                    endMessage = streamEndMessage;
                }
                monitoredReply = null;
                if (ok) {
                    listenStatus = endMessage;
                    control(endMessage.isEmpty() ? "listen" : "listen_without_history");
                }
                else {
                    interrupt();
                    listener.status("语音播放失败，正在继续收听", false);
                }
            }));
        }
        ui.post(() -> {
            if (!closing && !interrupting) {
                Log.d(TIMING_TAG, "audio_stream_received");
                listener.status("正在回答…", true);
            }
        });
    }

    private void play(String path, String text) {
        listener.status("准备播报…", true);
        playVoiceAsset(path, text, null, 0, error -> {
            stopReply();
            if (error != null) listener.status(error, false);
            control("listen");
        });
    }

    private void playNextSegment() {
        if (closing || interrupting || segmentPlaying || segments.isEmpty()) return;
        File file = null;
        if (segmentPrefetch != null) {
            // The prefetch owns the head of the queue until it finishes. Reuse
            // that request even if the previous sentence ends first.
            if (!segmentPrefetch.isFinished()) return;
            file = segmentPrefetch.takeFile();
            segmentPrefetch = null;
        }
        JSONObject next = segments.removeFirst();
        playingSegmentFile = file;
        segmentPlaying = true;
        playVoiceAsset(next.optString("audio_url"), next.optString("text"), file, ++segmentNumber, error -> {
            if (error != null) {
                failSegments(error);
                return;
            }
            segmentPlaying = false;
            audio.stopPlayback();
            deletePlayingSegmentFile();
            playNextSegment();
            finishSegmentsIfDrained("");
        });
        if (segmentPlaying) prefetchNextSegment();
    }

    private void prefetchNextSegment() {
        JSONObject next = segments.peekFirst();
        if (next == null || segmentPrefetch != null) return;
        String path = next.optString("audio_url");
        if (!path.startsWith("/api/v1/tts?")) return;
        segmentPrefetch = audio.prefetchVoiceUrl(api.getBaseUrl() + path, api.getDeviceToken(), this::playNextSegment);
    }

    private void failSegments(String error) {
        stopVoiceAudio();
        segments.clear();
        segmentPlaying = false;
        segmentError = error;
        listener.status(error, true);
        finishSegmentsIfDrained("");
    }

    private void finishSegmentsIfDrained(String modelError) {
        if (!modelError.isEmpty() && segmentError.isEmpty()) segmentError = modelError;
        if (!segmentStream || !segmentEnded || segmentPlaying || !segments.isEmpty()) return;
        String error = segmentError;
        stopReply();
        listenStatus = error;
        control(error.isEmpty() ? "listen" : "listen_without_history");
    }

    private void playVoiceAsset(String path, String text, File file, int number, Consumer<String> done) {
        if (!path.startsWith("/api/v1/tts?")) {
            done.accept("已收到字幕，语音暂时不可用");
            return;
        }
        final int generation = ++playback;
        prepareTimeout = () -> {
            if (closing || playback != generation) return;
            prepareTimeout = null;
            done.accept("语音加载超时，正在继续收听");
        };
        ui.postDelayed(prepareTimeout, PREPARE_TIMEOUT_MS);
        AudioHelper.PlayCallback callback = (playing, error) -> {
            if (closing || playback != generation) return;
            if (prepareTimeout != null) { ui.removeCallbacks(prepareTimeout); prepareTimeout = null; }
            if (playing) {
                monitoredReply = new VoiceBargeIn.Playback(true);
                if (number <= 1) Log.d(TIMING_TAG, "tts_playback_started");
                if (number != 0) Log.d(TIMING_TAG, "tts_segment_started index=" + number
                        + " source=" + (file == null ? "remote" : "prefetched"));
                listener.status("正在回答…", true);
            } else {
                monitoredReply = null;
                if (number != 0 && error == null) Log.d(TIMING_TAG, "tts_segment_completed index=" + number);
                playback++;
                done.accept(error == null ? null : "语音播放失败，正在继续收听");
            }
        };
        if (file != null) audio.playVoiceFile(file, text, callback);
        else audio.playVoiceUrl(api.getBaseUrl() + path, text, api.getDeviceToken(), callback);
    }

    private static final class VoiceInput {
        final AudioRecord record;
        final int source, channels;
        final short[] samples;
        AcousticEchoCanceler echo;
        int channel;

        VoiceInput(AudioRecord record, int source, int channels) {
            this.record = record;
            this.source = source;
            this.channels = channels;
            this.samples = new short[FRAME_SAMPLES * channels];
        }

        static VoiceInput open() {
            int comm = MediaRecorder.AudioSource.VOICE_COMMUNICATION;
            int voice = MediaRecorder.AudioSource.VOICE_RECOGNITION;
            int mic = MediaRecorder.AudioSource.MIC;
            // Keep the known-working voice-recognition route on the LX04. Echo cancellation
            // is only added during playback and never used to select the capture source.
            int[][] modes = {{voice, 2}, {mic, 2}, {voice, 1}, {mic, 1}, {comm, 2}, {comm, 1}};
            for (int[] mode : modes) {
                AudioRecord record = null;
                try {
                    int mask = mode[1] == 2 ? AudioFormat.CHANNEL_IN_STEREO : AudioFormat.CHANNEL_IN_MONO;
                    int minimum = AudioRecord.getMinBufferSize(RATE, mask, AudioFormat.ENCODING_PCM_16BIT);
                    if (minimum <= 0) continue;
                    record = new AudioRecord(mode[0], RATE, mask, AudioFormat.ENCODING_PCM_16BIT,
                            Math.max(minimum, FRAME_SAMPLES * mode[1] * 2 * 8));
                    if (record.getState() == AudioRecord.STATE_INITIALIZED) {
                        VoiceInput input = new VoiceInput(record, mode[0], mode[1]);
                        input.start();
                        input.stop();
                        return input;
                    }
                } catch (RuntimeException ignored) { }
                if (record != null) try { record.release(); } catch (RuntimeException ignored) { }
            }
            return null;
        }

        boolean canMonitorPlayback() {
            try {
                return channels == 2 && AcousticEchoCanceler.isAvailable();
            } catch (RuntimeException ignored) { }
            return false;
        }

        boolean startEcho() {
            try {
                if (echo == null) echo = AcousticEchoCanceler.create(record.getAudioSessionId());
                if (echo != null && (echo.getEnabled()
                        || (echo.setEnabled(true) == 0 && echo.getEnabled()))) return true;
            } catch (RuntimeException ignored) { }
            releaseEcho();
            return false;
        }

        void releaseEcho() {
            if (echo == null) return;
            try { echo.setEnabled(false); } catch (RuntimeException ignored) { }
            try { echo.release(); } catch (RuntimeException ignored) { }
            echo = null;
        }

        String description() {
            String route = source == MediaRecorder.AudioSource.VOICE_COMMUNICATION ? "通话音源"
                    : source == MediaRecorder.AudioSource.VOICE_RECOGNITION ? "识别音源" : "麦克风音源";
            return route + " · " + channels + " 声道";
        }

        void start() {
            channel = 0;
            record.startRecording();
            if (record.getRecordingState() != AudioRecord.RECORDSTATE_RECORDING) throw new IllegalStateException();
        }

        void stop() { record.stop(); }

        int read(byte[] output, int offset) {
            int n = record.read(samples, 0, (output.length - offset) / 2 * channels, AudioRecord.READ_NON_BLOCKING);
            if (n <= 0) return n;
            int start = offset;
            for (int i = 0; i < n; i++) {
                if (channel == 0) {
                    short value = samples[i];
                    output[offset++] = (byte) value;
                    output[offset++] = (byte) (value >>> 8);
                }
                channel = (channel + 1) % channels;
            }
            return offset - start;
        }

        void close() {
            try { record.stop(); } catch (RuntimeException ignored) { }
            releaseEcho();
            try { record.release(); } catch (RuntimeException ignored) { }
        }
    }
}
