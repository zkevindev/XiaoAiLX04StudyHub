package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;

/** User intent survives service restarts; foreground/external UI state is process-local. */
public final class LauncherReturnState {
    private final SharedPreferences prefs;
    private static final Object LOCK = new Object();
    private static boolean studyVisible, externalUi;

    public LauncherReturnState(Context context) {
        this(context.getSharedPreferences("lx04_launcher_return_v1", Context.MODE_PRIVATE));
    }
    public LauncherReturnState(SharedPreferences prefs) { this.prefs = prefs; }
    public void studyResumed() {
        synchronized (LOCK) {
            studyVisible = true; externalUi = false;
            prefs.edit().putBoolean("prefer_study", true).apply();
        }
    }
    public void studyPaused() { synchronized (LOCK) { studyVisible = false; } }
    public void chooseStock() {
        synchronized (LOCK) { externalUi = false; prefs.edit().putBoolean("prefer_study", false).apply(); }
    }
    public void chooseStudy() {
        synchronized (LOCK) { externalUi = false; prefs.edit().putBoolean("prefer_study", true).apply(); }
    }
    public void externalStarted() { synchronized (LOCK) { externalUi = true; } }
    public void externalFailed() { synchronized (LOCK) { externalUi = false; } }
    public boolean shouldRestore(boolean interactive, boolean locked) {
        synchronized (LOCK) { return interactive && !locked && !studyVisible && !externalUi && prefs.getBoolean("prefer_study", true); }
    }
    public boolean shouldShowPill(boolean interactive) {
        synchronized (LOCK) { return interactive && !studyVisible && !externalUi; }
    }
}
