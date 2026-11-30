package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;

/** Durable connection-scoped partner choice that survives offline and stale bootstrap replies. */
public final class PetSelectionStore {
    private final SharedPreferences prefs;
    private final String prefix;

    public PetSelectionStore(Context context, String scope) {
        prefs = context.getSharedPreferences("lx04_pet_selection_v1", Context.MODE_PRIVATE);
        prefix = (scope == null ? "" : scope) + ":";
    }

    public static String normalize(String kind) {
        return "dog".equals(kind) || "bunny".equals(kind) ? kind : "cat";
    }

    public String kind(String fallback) {
        synchronized (prefs) {
            String stored = prefs.getString(prefix + "kind", null);
            return normalize(stored == null ? fallback : stored);
        }
    }

    public boolean pending() {
        synchronized (prefs) {
            return prefs.getString(prefix + "kind", null) != null
                    && prefs.getBoolean(prefix + "pending", false);
        }
    }

    public boolean choose(String kind) {
        synchronized (prefs) { return save(normalize(kind), true); }
    }

    public String reconcile(String serverKind) {
        synchronized (prefs) {
            if (serverKind == null || serverKind.trim().isEmpty()) return kind("cat");
            String server = normalize(serverKind);
            if (pending()) {
                String desired = kind("cat");
                if (server.equals(desired)) save(desired, false);
                return desired;
            }
            String stored = prefs.getString(prefix + "kind", null);
            if (!server.equals(stored)) save(server, false);
            return kind("cat");
        }
    }

    // Callers hold prefs, which also serializes separate store instances for one connection.
    private boolean save(String kind, boolean pending) {
        String oldKind = prefs.getString(prefix + "kind", null);
        boolean oldPending = prefs.getBoolean(prefix + "pending", false);
        try {
            if (prefs.edit().putString(prefix + "kind", kind)
                    .putBoolean(prefix + "pending", pending).commit()) return true;
        } catch (RuntimeException ignored) { }
        // Android commit() can fail on disk after updating the in-process map.
        // Restore that map too: a failed choose must not appear successful on the next read.
        try {
            SharedPreferences.Editor restore = prefs.edit().putBoolean(prefix + "pending", oldPending);
            if (oldKind == null) restore.remove(prefix + "kind");
            else restore.putString(prefix + "kind", oldKind);
            restore.commit();
        } catch (RuntimeException ignored) { }
        return false;
    }
}
