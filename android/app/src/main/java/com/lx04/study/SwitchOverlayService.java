package com.lx04.study;

import android.app.KeyguardManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.graphics.PixelFormat;
import android.graphics.Typeface;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.provider.Settings;
import android.util.DisplayMetrics;
import android.util.Log;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.WindowManager;
import android.widget.LinearLayout;
import android.widget.TextView;

/** Keeps a return route alive when Xiaomi's wake screen replaces the HOME activity. */
public class SwitchOverlayService extends Service {
    private static final String TAG = "LX04-Return", CHANNEL = "lx04_return_to_study";
    public static final String ACTION_RETURN = "com.lx04.study.RETURN_TO_STUDY";
    private final Handler ui = new Handler(Looper.getMainLooper());
    private LauncherReturnState state;
    private WindowManager wm;
    private View pillView;
    private boolean screenOff;

    public static Intent studyIntent(Context context) {
        return new Intent(context, MainActivity.class).setAction(ACTION_RETURN)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT | Intent.FLAG_ACTIVITY_SINGLE_TOP);
    }

    public static void refresh(Context context) {
        try {
            Intent service = new Intent(context, SwitchOverlayService.class);
            if (Build.VERSION.SDK_INT >= 26) context.startForegroundService(service);
            else context.startService(service);
        } catch (Exception e) { Log.w(TAG, "Unable to refresh return service", e); }
    }

    /** System installers/settings must remain free of overlay windows and wake redirects. */
    public static void startExternalActivity(Context context, Intent intent) {
        LauncherReturnState state = new LauncherReturnState(context);
        state.externalStarted(); refresh(context);
        try { context.startActivity(intent); }
        catch (RuntimeException e) { state.externalFailed(); refresh(context); throw e; }
    }

    private final Runnable restoreAfterWake = new Runnable() {
        @Override public void run() {
            KeyguardManager keyguard = (KeyguardManager) getSystemService(KEYGUARD_SERVICE);
            boolean locked = keyguard != null && keyguard.isKeyguardLocked();
            if (state.shouldRestore(interactive(), locked)) openStudy();
            refreshPill();
        }
    };
    private final Runnable refreshAfterWake = new Runnable() {
        @Override public void run() { refreshPill(); }
    };
    private final BroadcastReceiver screenReceiver = new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) {
            if (Intent.ACTION_SCREEN_OFF.equals(intent.getAction())) {
                screenOff = true; ui.removeCallbacksAndMessages(null); hidePill();
            } else if (Intent.ACTION_SCREEN_ON.equals(intent.getAction()) || Intent.ACTION_USER_PRESENT.equals(intent.getAction())) {
                screenOff = false;
                ui.removeCallbacksAndMessages(null);
                refreshPill();
                // A second bounded attempt covers the stock launcher appearing after the first wake callback.
                ui.postDelayed(restoreAfterWake, 400);
                ui.postDelayed(restoreAfterWake, 1800);
                ui.postDelayed(refreshAfterWake, 3500);
            }
        }
    };

    @Override public void onCreate() {
        super.onCreate();
        state = new LauncherReturnState(this);
        PowerManager power = (PowerManager) getSystemService(POWER_SERVICE);
        screenOff = power != null && !power.isInteractive();
        NotificationManager notifications = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        if (Build.VERSION.SDK_INT >= 26 && notifications != null) {
            NotificationChannel channel = new NotificationChannel(CHANNEL, "学习桌面返回入口", NotificationManager.IMPORTANCE_LOW);
            channel.setSound(null, null); channel.enableVibration(false);
            notifications.createNotificationChannel(channel);
        }
        Notification.Builder note = Build.VERSION.SDK_INT >= 26 ? new Notification.Builder(this, CHANNEL) : new Notification.Builder(this);
        note.setSmallIcon(android.R.drawable.ic_menu_view).setContentTitle("学习桌面")
                .setContentText("点击返回学习桌面 · 亮屏后自动恢复")
                .setContentIntent(PendingIntent.getActivity(this, 0, studyIntent(this), PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE))
                .setOngoing(true).setShowWhen(false).setPriority(Notification.PRIORITY_LOW);
        startForeground(104, note.build());
        IntentFilter filter = new IntentFilter();
        filter.addAction(Intent.ACTION_SCREEN_OFF); filter.addAction(Intent.ACTION_SCREEN_ON); filter.addAction(Intent.ACTION_USER_PRESENT);
        registerReceiver(screenReceiver, filter);
    }

    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public int onStartCommand(Intent intent, int flags, int startId) {
        refreshPill(); return START_STICKY;
    }

    private boolean interactive() {
        PowerManager power = (PowerManager) getSystemService(POWER_SERVICE);
        return !screenOff && (power == null || power.isInteractive());
    }
    private void refreshPill() {
        if (state.shouldShowPill(interactive())) showPill(); else hidePill();
    }
    private void openStudy() {
        state.chooseStudy();
        try { startActivity(studyIntent(this)); }
        catch (Exception e) { Log.w(TAG, "Unable to return to study; keeping return entry", e); }
        // Hide only after MainActivity confirms it is visible, so a failed launch never loses the entry.
    }
    private void hidePill() {
        if (wm != null && pillView != null) {
            try { wm.removeView(pillView); } catch (Exception ignored) { }
        }
        pillView = null;
    }
    private void showPill() {
        if (pillView != null || (Build.VERSION.SDK_INT >= 23 && !Settings.canDrawOverlays(this))) return;
        wm = (WindowManager) getSystemService(WINDOW_SERVICE);
        if (wm == null) return;

        LinearLayout pill = new LinearLayout(this);
        pill.setOrientation(LinearLayout.HORIZONTAL); pill.setGravity(Gravity.CENTER_VERTICAL);
        pill.setMinimumHeight(Theme.dp(this, 48));
        pill.setPadding(Theme.dp(this, 12), Theme.dp(this, 7), Theme.dp(this, 12), Theme.dp(this, 7));
        pill.setContentDescription("返回学习桌面，可拖动位置");
        pill.setBackground(Theme.box(this, 0xEEFCF9F2, Theme.ink(), 1.4f, 18f));
        View dot = new View(this);
        dot.setBackground(Theme.box(this, Theme.accent(), 0, 0, 4f));
        LinearLayout.LayoutParams dlp = new LinearLayout.LayoutParams(Theme.dp(this, 8), Theme.dp(this, 8));
        dlp.rightMargin = Theme.dp(this, 6); pill.addView(dot, dlp);
        TextView tv = new TextView(this);
        tv.setText("学习桌面 ›"); tv.setTextSize(13.5f); tv.setTextColor(Theme.ink());
        tv.setTypeface(Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)); pill.addView(tv);

        int type = Build.VERSION.SDK_INT >= 26 ? WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY : WindowManager.LayoutParams.TYPE_PHONE;
        final WindowManager.LayoutParams lp = new WindowManager.LayoutParams(WindowManager.LayoutParams.WRAP_CONTENT,
                WindowManager.LayoutParams.WRAP_CONTENT, type, WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE, PixelFormat.TRANSLUCENT);
        lp.gravity = Gravity.TOP | Gravity.END; lp.x = Theme.dp(this, 10); lp.y = Theme.dp(this, 14);
        pill.setOnClickListener(new View.OnClickListener() { @Override public void onClick(View v) { openStudy(); } });
        pill.setOnTouchListener(new View.OnTouchListener() {
            private int startX, startY;
            private float touchX, touchY;
            private boolean moved;
            @Override public boolean onTouch(View v, MotionEvent event) {
                switch (event.getAction()) {
                    case MotionEvent.ACTION_DOWN:
                        startX = lp.x; startY = lp.y; touchX = event.getRawX(); touchY = event.getRawY(); moved = false; return true;
                    case MotionEvent.ACTION_MOVE:
                        float dx = event.getRawX() - touchX, dy = event.getRawY() - touchY;
                        if (Math.abs(dx) > 8 || Math.abs(dy) > 8) moved = true;
                        DisplayMetrics size = new DisplayMetrics(); wm.getDefaultDisplay().getMetrics(size);
                        lp.x = Math.max(0, Math.min(Math.max(0, size.widthPixels - v.getWidth()), startX - Math.round(dx)));
                        lp.y = Math.max(0, Math.min(Math.max(0, size.heightPixels - v.getHeight()), startY + Math.round(dy)));
                        try { wm.updateViewLayout(v, lp); } catch (Exception ignored) { }
                        return true;
                    case MotionEvent.ACTION_UP:
                        if (!moved) v.performClick(); return true;
                    case MotionEvent.ACTION_CANCEL: return true;
                    default: return false;
                }
            }
        });
        try { wm.addView(pill, lp); pillView = pill; }
        catch (Exception e) { Log.w(TAG, "Return overlay unavailable; notification remains", e); }
    }

    @Override public void onDestroy() {
        ui.removeCallbacksAndMessages(null);
        try { unregisterReceiver(screenReceiver); } catch (Exception ignored) { }
        hidePill(); stopForeground(true); super.onDestroy();
    }
}
