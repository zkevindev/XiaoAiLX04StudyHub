package com.lx04.study;

import android.content.Context;

final class WakeWordEngineFactory {
    private WakeWordEngineFactory() {}

    static WakeWordEngine create(Context context, WakeWordEngine.Callback callback) {
        return new SherpaWakeWordEngine(context, callback);
    }
}
