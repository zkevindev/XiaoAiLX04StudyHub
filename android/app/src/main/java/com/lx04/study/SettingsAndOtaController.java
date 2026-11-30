package com.lx04.study;

import android.app.AlertDialog;
import android.content.Intent;
import android.provider.Settings;
import android.text.InputType;
import android.view.inputmethod.InputMethodManager;
import android.content.Context;
import android.widget.ScrollView;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.Locale;
import java.util.Random;

/**
 * OTA wireless update flow, parent math gate, device connection settings, and launcher switcher.
 */
final class SettingsAndOtaController {
    private SettingsAndOtaController() {}

    static int getLocalVersionCode(MainActivity a) {
        try {
            return a.getPackageManager().getPackageInfo(a.getPackageName(), 0).versionCode;
        } catch (Exception e) {
            return 1;
        }
    }

    static String getLocalVersionName(MainActivity a) {
        try {
            return a.getPackageManager().getPackageInfo(a.getPackageName(), 0).versionName;
        } catch (Exception e) {
            return "1.0.0";
        }
    }

    static void checkAndPromptOta(final MainActivity a) {
        Runnable returnToPage = "parent_settings".equals(a.currentPage) ? () -> showParentSettings(a) : a::showHome;
        a.currentPage = "ota";
        LinearLayout page = a.makeSubPage("检查更新", "", returnToPage);
        LinearLayout panel = paperCard(a);
        ((LinearLayout) page.getChildAt(2)).addView(panel, new LinearLayout.LayoutParams(-1, -2));
        TextView status = a.makeText("正在检查更新…", 28, Theme.ink(), true);
        TextView version = a.makeText("当前版本 v" + getLocalVersionName(a), 15, Theme.ink2(), false);
        final TextView notes = a.makeText("", 13, Theme.ink2(), false);
        notes.setMaxLines(4);
        panel.addView(status);
        panel.addView(version);
        panel.addView(notes);
        LinearLayout actions = a.makeBtnBar();
        panel.addView(actions);
        TextView download = a.makeHwBtn("下载更新", true, false, null);
        download.setVisibility(android.view.View.GONE);
        actions.addView(download, a.btnLp(true));
        TextView later = a.makeHwBtn("返回", false, false, a::onBackPressed);
        actions.addView(later, a.btnLp(false));

        long generation = a.pageGeneration;
        String profile = a.currentProfileKey();
        ApiClient connection = a.api.snapshot();
        a.bg.execute(() -> {
            try {
                JSONObject ota = connection.getOtaLatest();
                a.ui.post(() -> {
                    if (!a.isPageCurrent(generation, profile)) return;
                    int code = ota.optInt("version_code", 0);
                    if (!ota.optBoolean("available", false) || code <= getLocalVersionCode(a)) {
                        status.setText("当前已是最新版本");
                        return;
                    }
                    String name = ota.optString("version_name", "");
                    long bytes = ota.optLong("size_bytes", 0);
                    status.setText("发现新版本 v" + name);
                    version.setText("当前 v" + getLocalVersionName(a) + " · " + String.format(Locale.US, "%.1f MB", bytes / 1048576.0));
                    notes.setText(ota.optString("notes", ""));
                    download.setVisibility(android.view.View.VISIBLE);
                    later.setText("以后再说");
                    download.setOnClickListener(view -> {
                        download.setEnabled(false);
                        status.setText("正在下载更新…");
                        OtaUpdater.downloadAndInstall(a, connection, ota, new OtaUpdater.Listener() {
                            @Override public void onProgress(int percent, String detail) {
                                if (a.isPageCurrent(generation, profile)) status.setText("正在下载更新 " + percent + "%");
                            }

                            @Override public void onError(String message) {
                                if (a.isPageCurrent(generation, profile)) {
                                    status.setText("更新失败");
                                    notes.setText(message);
                                    download.setEnabled(true);
                                } else a.toast("更新失败：" + message);
                            }

                            @Override public void onReadyToInstall() {
                                if (a.isPageCurrent(generation, profile)) {
                                    status.setText("下载已完成");
                                    notes.setText("安装时会打开 Android 系统安装界面。");
                                }
                            }
                        });
                    });
                });
            } catch (Exception error) {
                a.ui.post(() -> {
                    if (!a.isPageCurrent(generation, profile)) return;
                    status.setText("检查更新失败");
                    notes.setText(error.getMessage());
                });
            }
        });
    }

    static void openParentGate(final MainActivity a) {
        Random random = new Random();
        int x = random.nextInt(7) + 12, y = random.nextInt(5) + 4;
        a.currentPage = "parent_gate";
        LinearLayout page = a.makeSubPage("家长验证", "", a::showHome);
        LinearLayout card = paperCard(a);
        ((LinearLayout) page.getChildAt(2)).addView(card, new LinearLayout.LayoutParams(-1, -2));
        card.setFocusableInTouchMode(true);
        card.requestFocus();
        card.addView(a.makeText("请计算", 17f, Theme.ink2(), true));
        card.addView(a.makeText(x + " × " + y + " = ?", 36f, Theme.ink(), true));
        EditText input = new EditText(a);
        input.setSingleLine(true);
        input.setInputType(InputType.TYPE_CLASS_NUMBER);
        input.setHint("输入答案");
        card.addView(input, new LinearLayout.LayoutParams(a.dp(185), a.dp(43)));
        TextView status = a.makeText("", 13f, Theme.accent(), true);
        card.addView(status, new LinearLayout.LayoutParams(-1, -2));
        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("验证", true, false, () -> {
            if (!String.valueOf(x * y).equals(input.getText().toString().trim())) {
                status.setText("答案不对，请再试一次");
                return;
            }
            InputMethodManager keyboard = (InputMethodManager) a.getSystemService(Context.INPUT_METHOD_SERVICE);
            if (keyboard != null) keyboard.hideSoftInputFromWindow(input.getWindowToken(), 0);
            showParentSettings(a);
        }), new LinearLayout.LayoutParams(a.dp(98), a.dp(32)));
        LinearLayout.LayoutParams cancel = new LinearLayout.LayoutParams(a.dp(98), a.dp(32));
        cancel.leftMargin = a.dp(10);
        bar.addView(a.makeHwBtn("返回", false, false, a::onBackPressed), cancel);
        card.addView(bar);
    }

    private static LinearLayout paperCard(MainActivity a) {
        LinearLayout card = new LinearLayout(a);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(a.dp(18), a.dp(12), a.dp(18), a.dp(14));
        card.setBackground(Theme.box(a, Theme.paperCard(), Theme.rule(), .75f, 12));
        return card;
    }

    private static void showParentSettings(final MainActivity a) {
        a.currentPage = "parent_settings";
        LinearLayout page = a.makeSubPage("家长设置", "", a::showHome);
        LinearLayout body = (LinearLayout) page.getChildAt(2);
        ScrollView scroll = new ScrollView(a);
        LinearLayout form = paperCard(a);
        scroll.addView(form, new ScrollView.LayoutParams(-1, -2));
        body.addView(scroll, new LinearLayout.LayoutParams(-1, 0, 1f));
        form.setFocusableInTouchMode(true);
        form.requestFocus();

        form.addView(a.makeText("Go 后端地址", 15f, Theme.ink(), true));
        EditText url = new EditText(a);
        url.setSingleLine(true);
        url.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        url.setTextSize(15f);
        url.setText(a.api.getBaseUrl());
        form.addView(url, new LinearLayout.LayoutParams(-1, a.dp(40)));

        form.addView(a.makeText("设备凭据 · DEVICE_TOKEN", 15f, Theme.ink(), true));
        EditText token = new EditText(a);
        token.setSingleLine(true);
        token.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        token.setTextSize(15f);
        token.setText(a.api.getDeviceToken());
        form.addView(token, new LinearLayout.LayoutParams(-1, a.dp(40)));

        LinearLayout actions = a.makeBtnBar();
        actions.addView(a.makeHwBtn("保存连接设置", true, false, () -> {
            String before = a.currentProfileKey();
            a.api.setBaseUrl(url.getText().toString());
            a.api.setDeviceToken(token.getText().toString());
            if (!before.equals(a.currentProfileKey())) {
                a.activeTodoId = a.focusTodoId = -1;
                a.focusRunning = false;
                a.focusRemainSec = 0;
                a.todos = new JSONArray();
                a.starsTotal = 0;
                a.streakDays = 0;
                a.homeScrollY = 0;
                if (a.petOverlayActive) a.exitPetStandby();
                a.serverOnline = false;
                a.restoreOfflineCache(true);
                a.audio.stopPlayback();
                a.buildShell();
            }
            InputMethodManager keyboard = (InputMethodManager) a.getSystemService(Context.INPUT_METHOD_SERVICE);
            if (keyboard != null) keyboard.hideSoftInputFromWindow(token.getWindowToken(), 0);
            a.showHome();
            if (a.wsClient != null) a.wsClient.reconnect();
            a.syncBootstrap(true);
            a.flushCompletions(true);
            a.toast("已保存，正在重新同步…");
        }), a.btnLp(true));
        actions.addView(a.makeHwBtn("检查更新", false, false, () -> checkAndPromptOta(a)), a.btnLp(false));
        form.addView(actions);

        LinearLayout tools = a.makeBtnBar();
        tools.addView(a.makeHwBtn("系统 Wi-Fi 设置", false, false, () -> {
            try { SwitchOverlayService.startExternalActivity(a, new Intent(Settings.ACTION_WIFI_SETTINGS)); }
            catch (RuntimeException unavailable) {
                SwitchOverlayService.startExternalActivity(a, new Intent(Settings.ACTION_SETTINGS));
            }
        }), a.btnLp(true));
        tools.addView(a.makeHwBtn("切换小爱桌面", false, false, () -> confirmStockLauncher(a, () -> showParentSettings(a))), a.btnLp(false));
        form.addView(tools);
    }

    static void confirmStockLauncher(MainActivity a, Runnable onBack) {
        a.currentPage = "switch_launcher";
        LinearLayout page = a.makeSubPage("切换小爱桌面", "", onBack);
        LinearLayout panel = paperCard(a);
        ((LinearLayout) page.getChildAt(2)).addView(panel, new LinearLayout.LayoutParams(-1, -2));
        panel.addView(a.makeText("回到小爱桌面？", 30, Theme.ink(), true));
        panel.addView(a.makeText("要回学习桌时，可以重新打开学习桌 App。", 15, Theme.ink2(), false));
        LinearLayout bar = a.makeBtnBar();
        bar.addView(a.makeHwBtn("取消", false, false, a::onBackPressed), a.btnLp(true));
        bar.addView(a.makeHwBtn("确认切换", true, false, () -> {
            a.showHome();
            switchToXiaoAiLauncher(a);
        }), a.btnLp(false));
        panel.addView(bar);
    }

    static void switchToXiaoAiLauncher(MainActivity a) {
        LauncherReturnState returnState = new LauncherReturnState(a);
        try {
            returnState.chooseStock(); SwitchOverlayService.refresh(a);
            Intent intent = new Intent();
            intent.setClassName("com.xiaomi.micolauncher", "com.xiaomi.micolauncher.Launcher");
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            a.startActivity(intent);
        } catch (Exception e) {
            returnState.studyResumed(); SwitchOverlayService.refresh(a);
            a.toast("无法打开小米桌面，请确认未停用 com.xiaomi.micolauncher");
        }
    }
}
