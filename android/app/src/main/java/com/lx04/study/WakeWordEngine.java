package com.lx04.study;

/** Controls optional wake-word capture and its handoff to manual recordings. */
interface WakeWordEngine {
    interface Callback {
        void onWakeDetected(String keyword);
        void onStateChanged(boolean listening, String statusNote);
    }

    void configureAndStart(String word, String pinyin, boolean enabled);
    void setPausedByLifecycle(boolean paused);
    void setPlaybackSpeech(String text);
    void setPausedByPlayback(boolean paused);
    void setPausedByRecording(boolean paused);
    void pauseForRecordingSync();
    void cancelPendingWake();
    void restart();
    void release();
    String diagnosticText();
}
