package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.Build;

import java.io.PrintWriter;
import java.io.StringWriter;
import java.text.SimpleDateFormat;
import java.util.ArrayDeque;
import java.util.Date;
import java.util.Locale;
import java.util.concurrent.ExecutorService;

/**
 * Lightweight ring-buffer diagnostics & crash reporter for remote troubleshooting from Parent UI.
 */
final class DeviceDiagnostics {
    private static final int MAX_LINES = 60;
    private static final String PREF = "lx04_diag_pref";
    private static final String KEY_CRASH = "last_crash";
    private static final ArrayDeque<String> RING = new ArrayDeque<String>(MAX_LINES);
    private static volatile boolean crashInstalled = false;

    private DeviceDiagnostics() {}

    static synchronized void log(String tag, String msg) {
        String ts = new SimpleDateFormat("MM-dd HH:mm:ss", Locale.US).format(new Date());
        String line = ts + " [" + tag + "] " + (msg == null ? "" : msg);
        if (RING.size() >= MAX_LINES) RING.removeFirst();
        RING.addLast(line);
    }

    static void installCrashHandler(final Context ctx) {
        if (crashInstalled || ctx == null) return;
        crashInstalled = true;
        final Context appCtx = ctx.getApplicationContext();
        final Thread.UncaughtExceptionHandler prev = Thread.getDefaultUncaughtExceptionHandler();
        Thread.setDefaultUncaughtExceptionHandler(new Thread.UncaughtExceptionHandler() {
            @Override
            public void uncaughtException(Thread t, Throwable e) {
                try {
                    StringWriter sw = new StringWriter();
                    e.printStackTrace(new PrintWriter(sw));
                    String trace = sw.toString();
                    if (trace.length() > 4000) trace = trace.substring(0, 4000);
                    String ts = new SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.US).format(new Date());
                    appCtx.getSharedPreferences(PREF, Context.MODE_PRIVATE)
                            .edit().putString(KEY_CRASH, "Crash @ " + ts + " (" + t.getName() + ")\n" + trace).commit();
                } catch (Throwable ignored) { }
                if (prev != null) prev.uncaughtException(t, e);
            }
        });
    }

    static synchronized String buildReport(Context ctx) {
        StringBuilder sb = new StringBuilder();
        sb.append("Model: ").append(Build.MANUFACTURER).append(" ").append(Build.MODEL)
                .append(" | Android ").append(Build.VERSION.RELEASE).append("\n");
        if (ctx != null) {
            SharedPreferences sp = ctx.getApplicationContext().getSharedPreferences(PREF, Context.MODE_PRIVATE);
            String crash = sp.getString(KEY_CRASH, "");
            if (crash != null && !crash.isEmpty()) {
                sb.append("\n=== 上次未捕获异常 ===\n").append(crash).append("\n");
            }
        }
        sb.append("\n=== 最近运行事件 ===\n");
        for (String line : RING) {
            sb.append(line).append("\n");
        }
        return sb.toString();
    }

    static void uploadAsync(final Context ctx, final ApiClient api, ExecutorService bg) {
        if (api == null || bg == null) return;
        final ApiClient snap = api.snapshot();
        final String report = buildReport(ctx);
        bg.execute(new Runnable() {
            @Override
            public void run() {
                try {
                    snap.uploadDiagnostics(report);
                    if (ctx != null) {
                        ctx.getApplicationContext().getSharedPreferences(PREF, Context.MODE_PRIVATE)
                                .edit().remove(KEY_CRASH).apply();
                    }
                } catch (Exception ignored) { }
            }
        });
    }
}
