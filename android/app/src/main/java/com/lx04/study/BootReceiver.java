package com.lx04.study;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/**
 * Ensures LX04 Study Launcher starts automatically on boot AND right after wireless OTA self-update.
 */
public class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (intent == null) return;
        String act = intent.getAction();
        if (Intent.ACTION_BOOT_COMPLETED.equals(act)
                || Intent.ACTION_LOCKED_BOOT_COMPLETED.equals(act)
                || Intent.ACTION_MY_PACKAGE_REPLACED.equals(act)
                || "android.intent.action.QUICKBOOT_POWERON".equals(act)) {
            Log.i("LX04-Boot", "Event received (" + act + "), launching Study Launcher...");
            try {
                Intent i = new Intent(context, MainActivity.class);
                i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP);
                context.startActivity(i);
            } catch (Throwable t) {
                Log.e("LX04-Boot", "Failed to start MainActivity", t);
            }
        }
    }
}
