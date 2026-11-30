package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashSet;
import java.util.Set;

/** Small, atomic, profile-scoped lesson checkpoints. Content includes the original quiz. */
public final class StudyProgressStore {
    public static final class Session {
        public final String kind, title, data;
        public final long sourceId, taskId, updatedAt;
        public final int index, total, score;

        Session(String kind, long sourceId, long taskId, String title, int index,
                int total, String data, int score, long updatedAt) {
            this.kind = kind; this.sourceId = sourceId; this.taskId = taskId;
            this.title = title; this.index = index; this.total = total;
            this.data = data; this.score = score; this.updatedAt = updatedAt;
        }
        public boolean atEnd() { return index >= total; }
    }

    private final SharedPreferences prefs;
    private final String scope;
    private static final String[] FIELDS = {"kind", "source", "task", "title", "index", "total", "data", "score", "updated"};

    public StudyProgressStore(Context context, String scope) {
        this(context.getSharedPreferences("lx04_learning_progress_v1", Context.MODE_PRIVATE), scope);
    }

    // Also accepts an in-memory SharedPreferences implementation for host verification.
    public StudyProgressStore(SharedPreferences prefs, String scope) {
        this.prefs = prefs;
        this.scope = scope + ":";
    }

    public static String profileKey(String baseUrl, String grade, String token) {
        try {
            byte[] hash = MessageDigest.getInstance("SHA-256").digest(
                    (baseUrl + "\n" + grade + "\n" + token).getBytes(StandardCharsets.UTF_8));
            StringBuilder out = new StringBuilder();
            for (byte b : hash) out.append(String.format(java.util.Locale.US, "%02x", b & 255));
            return out.toString();
        } catch (Exception e) { throw new IllegalStateException(e); }
    }

    private String key(String kind, long sourceId, long taskId) {
        return scope + kind + ":" + sourceId + ":" + taskId;
    }
    private Set<String> keys() {
        return new HashSet<>(prefs.getStringSet(scope + "keys", Collections.<String>emptySet()));
    }
    private boolean supported(String kind) {
        return "en".equals(kind) || "cn".equals(kind) || "math".equals(kind)
                || "story".equals(kind) || "task".equals(kind)
                || "cn_pinyin".equals(kind) || "cn_characters".equals(kind) || "cn_words".equals(kind) || "cn_reading".equals(kind);
    }
    private Session read(String key) {
        String kind = prefs.getString(key + ".kind", "");
        int total = prefs.getInt(key + ".total", 0), index = prefs.getInt(key + ".index", -1);
        String data = prefs.getString(key + ".data", "");
        if (!supported(kind) || total <= 0 || index < 0 || index > total || data.isEmpty()) return null;
        return new Session(kind, prefs.getLong(key + ".source", 0), prefs.getLong(key + ".task", -1),
                prefs.getString(key + ".title", ""), index, total, data,
                prefs.getInt(key + ".score", 0), prefs.getLong(key + ".updated", 0));
    }
    public synchronized Session load(String kind, long sourceId, long taskId) { return read(key(kind, sourceId, taskId)); }
    public synchronized Session latest() {
        return latest(null);
    }
    public synchronized Session latest(String kind) { return latest(kind, Long.MIN_VALUE); }
    public synchronized Session latest(String kind, long taskId) {
        Session latest = null;
        for (String key : keys()) {
            Session s = read(key);
            if (s != null && (kind == null || kind.equals(s.kind)) && (taskId == Long.MIN_VALUE || s.taskId == taskId) && (latest == null || s.updatedAt > latest.updatedAt)) latest = s;
        }
        return latest;
    }
    public synchronized Session save(String kind, long sourceId, long taskId, String title,
            int index, int total, String data, int score) {
        if (!supported(kind) || sourceId < 0 || total <= 0 || index < 0 || index > total
                || data == null || data.isEmpty()) throw new IllegalArgumentException("Invalid lesson checkpoint");
        String key = key(kind, sourceId, taskId);
        Set<String> keys = keys(); keys.add(key);
        long stamp = Math.max(System.currentTimeMillis(), prefs.getLong(scope + "tick", 0) + 1);
        SharedPreferences.Editor e = prefs.edit();
        e.putString(key + ".kind", kind).putLong(key + ".source", sourceId).putLong(key + ".task", taskId)
                .putString(key + ".title", title == null ? "" : title).putInt(key + ".index", index)
                .putInt(key + ".total", total).putString(key + ".data", data).putInt(key + ".score", score)
                .putLong(key + ".updated", stamp).putLong(scope + "tick", stamp);
        if (keys.size() > 16) {
            ArrayList<String> older = new ArrayList<>(keys); older.remove(key);
            Collections.sort(older, new Comparator<String>() {
                @Override public int compare(String a, String b) {
                    return Long.compare(prefs.getLong(a + ".updated", 0), prefs.getLong(b + ".updated", 0));
                }
            });
            while (keys.size() > 16) {
                String oldest = older.remove(0); keys.remove(oldest);
                for (String field : FIELDS) e.remove(oldest + "." + field);
            }
        }
        e.putStringSet(scope + "keys", keys).apply();
        return load(kind, sourceId, taskId);
    }
    public synchronized void clear(String kind, long sourceId, long taskId) {
        String key = key(kind, sourceId, taskId);
        Set<String> keys = keys(); keys.remove(key);
        SharedPreferences.Editor e = prefs.edit();
        for (String field : FIELDS) e.remove(key + "." + field);
        e.putStringSet(scope + "keys", keys).apply();
    }
    public synchronized void clearTask(long taskId) {
        for (String key : keys()) {
            Session s = read(key);
            if (s != null && s.taskId == taskId) clear(s.kind, s.sourceId, s.taskId);
        }
    }
    public synchronized void retainPendingTasks(Set<Long> pending) {
        for (String key : keys()) {
            Session s = read(key);
            if (s != null && s.taskId > 0 && !pending.contains(s.taskId)) clear(s.kind, s.sourceId, s.taskId);
        }
    }
}
