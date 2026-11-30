package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.IOException;
import java.text.SimpleDateFormat;
import java.util.ArrayList;
import java.util.Date;
import java.util.Locale;
import java.util.HashMap;
import java.util.TimeZone;
import java.util.UUID;

/** Atomic daily snapshot and durable outbox. All writes run on a worker thread. */
public final class OfflineTodoStore {
    private static final Object LOCK = new Object();
    private final SharedPreferences prefs;
    private final String key;
    private volatile long clockOffset;
    public static final class Entry {
        public final long todoId, retryAfter;
        public final String requestId, date, title, completedAt, error;
        public final boolean blocked;
        Entry(JSONObject value) {
            todoId = value.optLong("todo_id"); requestId = value.optString("request_id");
            date = value.optString("task_date"); title = value.optString("title");
            completedAt = value.optString("completed_at"); error = value.optString("error");
            blocked = value.optBoolean("blocked"); retryAfter = value.optLong("retry_after");
        }
    }
    public OfflineTodoStore(Context context, String scope) {
        this(context.getSharedPreferences("lx04_offline_todos_v1", Context.MODE_PRIVATE), scope);
    }
    public OfflineTodoStore(SharedPreferences prefs, String scope) {
        this.prefs = prefs; key = scope;
        synchronized (LOCK) { try { clockOffset = read().optLong("clock_offset"); } catch (Exception ignored) { } }
    }
    private JSONObject read() throws Exception {
        String raw = prefs.getString(key, "{}");
        // Never overwrite an unreadable outbox with an empty one.
        return new JSONObject(raw);
    }
    private void write(JSONObject state) throws Exception {
        state.put("version", state.optLong("version") + 1);
        if (!prefs.edit().putString(key, state.toString()).commit()) throw new IOException("本机存储未保存成功，请重试");
    }
    private static JSONArray queue(JSONObject state) { JSONArray q = state.optJSONArray("outbox"); return q == null ? new JSONArray() : q; }
    public long version() throws Exception { synchronized (LOCK) { return read().optLong("version"); } }
    public long now() {
        return System.currentTimeMillis() + clockOffset;
    }
    public static String day(long millis) { return format("yyyy-MM-dd", millis); }
    public static String timestamp(long millis) { return format("yyyy-MM-dd'T'HH:mm:ssXXX", millis); }
    private static String format(String pattern, long millis) {
        SimpleDateFormat f = new SimpleDateFormat(pattern, Locale.US);
        f.setTimeZone(TimeZone.getTimeZone("Asia/Shanghai")); return f.format(new Date(millis));
    }
    public boolean cacheBootstrap(JSONObject value, long expectedVersion, long receivedAt) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read();
            if (state.optLong("version") != expectedVersion) return false;
            JSONObject b = new JSONObject(value.toString());
            if (b.optJSONArray("todos") == null || b.optString("date").isEmpty()) throw new IOException("清单数据不完整");
            state.put("bootstrap", b);
            String serverTime = b.optString("server_time_iso");
            if (!serverTime.isEmpty()) {
                SimpleDateFormat f = new SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.US); f.setLenient(false);
                try { state.put("clock_offset", f.parse(serverTime).getTime() - receivedAt); } catch (Exception ignored) { }
            }
            write(state); clockOffset = state.optLong("clock_offset"); return true;
        }
    }
    public JSONObject bootstrap(long at) throws Exception {
        synchronized (LOCK) {
            JSONObject b = read().optJSONObject("bootstrap");
            b = b == null ? new JSONObject() : new JSONObject(b.toString());
            if (!day(at).equals(b.optString("date"))) b.put("todos", new JSONArray());
            return b;
        }
    }
    public JSONArray todos(long at) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read(), b = state.optJSONObject("bootstrap");
            JSONArray result = b != null && day(at).equals(b.optString("date")) ? b.optJSONArray("todos") : null;
            result = result == null ? new JSONArray() : new JSONArray(result.toString());
            HashMap<Long, Entry> pending = new HashMap<>();
            for (Entry entry : entries(state)) pending.put(entry.todoId, entry);
            for (int i = 0; i < result.length(); i++) {
                JSONObject todo = result.optJSONObject(i); if (todo == null) continue;
                Entry entry = pending.get(todo.optLong("id"));
                if (entry != null) {
                    todo.put("status", "done").put("_sync_state", entry.blocked ? "attention" : "pending");
                    todo.put("completed_at", entry.completedAt.length() >= 16 ? entry.completedAt.substring(11, 16) : "");
                }
            }
            return result;
        }
    }
    private ArrayList<Entry> entries(JSONObject state) {
        ArrayList<Entry> result = new ArrayList<>(); JSONArray q = queue(state);
        for (int i = 0; i < q.length(); i++) { JSONObject v = q.optJSONObject(i); if (v != null) result.add(new Entry(v)); }
        return result;
    }
    public ArrayList<Entry> entries() throws Exception { synchronized (LOCK) { return entries(read()); } }
    public Entry enqueue(JSONObject todo, long at) throws Exception {
        synchronized (LOCK) {
            if (todo == null || todo.optLong("id") <= 0 || todo.optString("task_date").isEmpty()) throw new IOException("这项任务尚未缓存，请先刷新清单");
            JSONObject state = read(); JSONArray q = queue(state);
            for (Entry entry : entries(state)) if (entry.todoId == todo.optLong("id")) return entry;
            if (q.length() >= 300) throw new IOException("待同步记录较多，请先连接家长后台");
            JSONObject value = new JSONObject().put("todo_id", todo.optLong("id"))
                    .put("task_date", todo.optString("task_date")).put("title", todo.optString("title"))
                    .put("request_id", UUID.randomUUID().toString()).put("completed_at", timestamp(at));
            q.put(value); state.put("outbox", q); write(state); return new Entry(value);
        }
    }
    public void acknowledge(Entry entry, JSONObject result) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read(); JSONArray old = queue(state), next = new JSONArray(); boolean found = false;
            for (int i = 0; i < old.length(); i++) {
                JSONObject item = old.getJSONObject(i);
                if (entry.requestId.equals(item.optString("request_id"))) found = true; else next.put(item);
            }
            if (!found) return;
            JSONObject updated = result.optJSONObject("todo");
            if (updated == null || updated.optLong("id") != entry.todoId || !("done".equals(updated.optString("status")) || "pending".equals(updated.optString("status")))) throw new IOException("服务器未确认任务状态");
            JSONObject b = state.optJSONObject("bootstrap");
            if (b != null) {
                JSONArray todos = b.optJSONArray("todos");
                if (todos != null) for (int i = 0; i < todos.length(); i++) {
                    JSONObject item = todos.optJSONObject(i);
                    if (item != null && item.optLong("id") == entry.todoId) todos.put(i, updated);
                }
                if (result.has("stars_total")) b.put("stars_total", result.optInt("stars_total"));
                if (result.has("streak_days")) b.put("streak_days", result.optInt("streak_days"));
            }
            state.put("outbox", next); write(state);
        }
    }
    public void updateResult(JSONObject result) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read(), b = state.optJSONObject("bootstrap"), todo = result.optJSONObject("todo");
            JSONArray items = b == null ? null : b.optJSONArray("todos");
            if (items != null && todo != null) for (int i = 0; i < items.length(); i++) {
                JSONObject item = items.optJSONObject(i);
                if (item != null && item.optLong("id") == todo.optLong("id")) items.put(i, todo);
            }
            write(state);
        }
    }
    public void failed(Entry entry, String error, boolean blocked, long at) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read(); JSONArray q = queue(state);
            for (int i = 0; i < q.length(); i++) {
                JSONObject value = q.getJSONObject(i);
                if (entry.requestId.equals(value.optString("request_id"))) {
                    int attempts = Math.min(7, value.optInt("attempts") + 1);
                    value.put("error", error == null ? "暂时无法连接" : error).put("blocked", blocked)
                            .put("attempts", attempts).put("retry_after", at + Math.min(300000L, 15000L * (1L << (attempts - 1))));
                }
            }
            state.put("outbox", q); write(state);
        }
    }
    public void discard(Entry entry) throws Exception {
        synchronized (LOCK) {
            JSONObject state = read(); JSONArray q = queue(state), next = new JSONArray();
            for (int i = 0; i < q.length(); i++) if (!entry.requestId.equals(q.getJSONObject(i).optString("request_id"))) next.put(q.getJSONObject(i));
            state.put("outbox", next); write(state);
        }
    }
}
