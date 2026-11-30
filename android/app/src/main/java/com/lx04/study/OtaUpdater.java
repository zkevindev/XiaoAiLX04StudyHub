package com.lx04.study;

import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.provider.Settings;

import org.json.JSONObject;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.security.MessageDigest;
import java.util.Locale;

/** Resumable, verified OTA download with installation outcome reporting. */
public class OtaUpdater {
    public interface Listener {
        void onProgress(int percent, String status);
        void onError(String message);
        void onReadyToInstall();
    }

    private static final int MAX_ATTEMPTS = 3;

    private static final class HttpStatusException extends Exception {
        final int status;
        HttpStatusException(int status) {
            super("下载失败 HTTP " + status);
            this.status = status;
        }
    }

    public static void downloadAndInstall(final Context ctx, final ApiClient api, final JSONObject otaMeta, final Listener listener) {
        final Handler ui = new Handler(Looper.getMainLooper());
        new Thread(new Runnable() {
            @Override public void run() {
                final int targetCode = otaMeta.optInt("version_code", 0);
                try {
                    String expectedSha = otaMeta.optString("sha256", "").trim().toLowerCase(Locale.US);
                    long expectedSize = otaMeta.optLong("size_bytes", 0L);
                    if (targetCode <= 0 || expectedSize <= 0 || !expectedSha.matches("[0-9a-f]{64}")) {
                        throw new Exception("更新信息缺少有效的版本、大小或 SHA-256 校验");
                    }
                    File outFile = new File(ctx.getCacheDir(), "ota_update.apk");
                    File partFile = new File(ctx.getCacheDir(), "ota_update.apk.part");
                    reportStatus(api, targetCode, "downloading", 0, "开始下载");
                    downloadWithResume(api, otaMeta, partFile, outFile, expectedSize, expectedSha, ui, listener);
                    verifyArchive(ctx, outFile, targetCode);
                    reportStatus(api, targetCode, "ready", 100, "安装包校验完成");
                    ui.post(new Runnable() {
                        @Override public void run() {
                            if (android.os.Build.VERSION.SDK_INT >= 26 && !ctx.getPackageManager().canRequestPackageInstalls()) {
                                listener.onError("需要开启「安装未知应用」权限，已为你打开设置页");
                                try {
                                    Intent perm = new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                                            Uri.parse("package:" + ctx.getPackageName()));
                                    perm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                                    SwitchOverlayService.startExternalActivity(ctx, perm);
                                } catch (Throwable ignored) {
                                }
                                return;
                            }
                            listener.onReadyToInstall();
                            launchInstaller(ctx, api, targetCode);
                        }
                    });
                } catch (final Exception e) {
                    final String message = e.getMessage() != null ? e.getMessage() : "更新失败";
                    reportStatus(api, targetCode, "error", 0, message);
                    ui.post(new Runnable() {
                        @Override public void run() { listener.onError(message); }
                    });
                }
            }
        }, "LX04-OTA").start();
    }

    private static void downloadWithResume(ApiClient api, JSONObject meta, File partFile, File outFile,
                                           long expectedSize, String expectedSha, Handler ui, Listener listener) throws Exception {
        Exception lastError = null;
        boolean reportedHalf = false;
        for (int attempt = 1; attempt <= MAX_ATTEMPTS; attempt++) {
            HttpURLConnection conn = null;
            try {
                long offset = partFile.exists() ? partFile.length() : 0L;
                if (offset > expectedSize) {
                    if (!partFile.delete()) throw new Exception("无法清理损坏的旧下载文件");
                    offset = 0;
                }
                if (offset == expectedSize) {
                    if (expectedSha.equals(sha256(partFile))) {
                        moveCompleted(partFile, outFile);
                        notifyProgress(ui, listener, 100, "安装包已下载，正在校验");
                        return;
                    }
                    if (!partFile.delete()) throw new Exception("无法清理校验失败的下载文件");
                    offset = 0;
                }
                String dlPath = meta.optString("download_url", "/api/v1/ota/download");
                conn = (HttpURLConnection) new URL(api.buildFullUrl(dlPath)).openConnection();
                conn.setConnectTimeout(10000);
                conn.setReadTimeout(60000);
                String token = api.getDeviceToken();
                if (token != null && !token.isEmpty()) conn.setRequestProperty("X-Device-Token", token);
                api.applyDeviceHeaders(conn);
                if (offset > 0) conn.setRequestProperty("Range", "bytes=" + offset + "-");
                int code = conn.getResponseCode();
                if (code == 416 && offset == expectedSize) continue;
                if (code >= 400) throw new HttpStatusException(code);
                boolean append = code == 206 && offset > 0;
                if (code == 206 && offset > 0 && !contentRangeMatches(conn.getHeaderField("Content-Range"), offset)) {
                    throw new Exception("服务器返回了错误的断点位置");
                }
                if (!append) offset = 0;
                long readTotal = offset;
                try (InputStream input = conn.getInputStream();
                     FileOutputStream output = new FileOutputStream(partFile, append)) {
                    byte[] buffer = new byte[16384];
                    int lastPercent = (int) Math.min(99, readTotal * 100L / expectedSize);
                    int n;
                    while ((n = input.read(buffer)) != -1) {
                        output.write(buffer, 0, n);
                        readTotal += n;
                        if (readTotal > expectedSize) throw new Exception("下载内容超过预期大小");
                        final int percent = (int) Math.min(99, readTotal * 100L / expectedSize);
                        if (percent != lastPercent && (percent % 5 == 0 || percent == 99)) {
                            lastPercent = percent;
                            notifyProgress(ui, listener, percent, "正在无线下载更新 " + percent + "%");
                        }
                        if (!reportedHalf && percent >= 50) {
                            reportedHalf = true;
                            reportStatus(api, meta.optInt("version_code"), "downloading", percent, "下载过半");
                        }
                    }
                }
                if (readTotal != expectedSize || partFile.length() != expectedSize) {
                    throw new Exception("下载连接中断，已保留进度");
                }
                if (!expectedSha.equals(sha256(partFile))) {
                    partFile.delete();
                    throw new Exception("安装包 SHA-256 校验失败");
                }
                moveCompleted(partFile, outFile);
                notifyProgress(ui, listener, 100, "下载完成，正在校验安装包");
                return;
            } catch (Exception e) {
                lastError = e;
                if (e instanceof HttpStatusException) {
                    int status = ((HttpStatusException) e).status;
                    if (status >= 400 && status < 500 && status != 408 && status != 429) throw e;
                }
                if (e.getMessage() != null && (e.getMessage().contains("SHA-256") || e.getMessage().contains("超过预期") || e.getMessage().contains("错误的断点"))) throw e;
                if (attempt < MAX_ATTEMPTS) {
                    int progress = partFile.exists() && expectedSize > 0 ? (int) Math.min(99, partFile.length() * 100L / expectedSize) : 0;
                    notifyProgress(ui, listener, progress, "连接中断，正在重试（" + (attempt + 1) + " / " + MAX_ATTEMPTS + "）");
                    reportStatus(api, meta.optInt("version_code"), "downloading", progress, "下载重试 " + (attempt + 1));
                    try { Thread.sleep(attempt * 1000L); } catch (InterruptedException interrupted) {
                        Thread.currentThread().interrupt();
                        throw new Exception("下载已取消");
                    }
                }
            } finally {
                if (conn != null) conn.disconnect();
            }
        }
        throw lastError != null ? lastError : new Exception("下载失败");
    }

    static boolean contentRangeMatches(String value, long offset) {
        return value != null && value.trim().startsWith("bytes " + offset + "-");
    }

    static String sha256(File file) throws Exception {
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        try (InputStream input = new FileInputStream(file)) {
            byte[] buffer = new byte[16384];
            int n;
            while ((n = input.read(buffer)) != -1) digest.update(buffer, 0, n);
        }
        StringBuilder out = new StringBuilder();
        for (byte b : digest.digest()) out.append(String.format(Locale.US, "%02x", b & 0xff));
        return out.toString();
    }

    private static void moveCompleted(File partFile, File outFile) throws Exception {
        if (outFile.exists() && !outFile.delete()) throw new Exception("无法替换旧安装包");
        if (!partFile.renameTo(outFile)) throw new Exception("保存安装包失败");
    }

    private static void verifyArchive(Context ctx, File file, int targetCode) throws Exception {
        PackageInfo info = ctx.getPackageManager().getPackageArchiveInfo(file.getAbsolutePath(), 0);
        if (info == null) throw new Exception("下载文件不是有效的 APK");
        if (!ctx.getPackageName().equals(info.packageName)) throw new Exception("安装包包名不匹配");
        if (info.versionCode != targetCode) throw new Exception("安装包版本与更新信息不一致");
    }

    private static void notifyProgress(Handler ui, Listener listener, final int percent, final String status) {
        ui.post(new Runnable() {
            @Override public void run() { listener.onProgress(percent, status); }
        });
    }

    private static void reportStatus(ApiClient api, int targetCode, String status, int progress, String message) {
        if (targetCode <= 0) return;
        try { api.reportOtaStatus(targetCode, status, progress, message); } catch (Exception ignored) { }
    }

    private static void launchInstaller(Context ctx, ApiClient api, int targetCode) {
        SharedPreferences prefs = ctx.getSharedPreferences("lx04_study_cfg", Context.MODE_PRIVATE);
        if (!prefs.edit().putInt("ota_pending_target", targetCode).commit()) {
            reportStatus(api, targetCode, "error", 0, "无法保存安装状态");
            return;
        }
        reportStatus(api, targetCode, "installing", 100, "已打开系统安装器");
        try {
            Intent install = new Intent(Intent.ACTION_VIEW);
            install.setDataAndType(ApkFileProvider.APK_URI, "application/vnd.android.package-archive");
            install.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            SwitchOverlayService.startExternalActivity(ctx, install);
        } catch (Throwable first) {
            try {
                Intent fallback = new Intent(Intent.ACTION_INSTALL_PACKAGE);
                fallback.setData(ApkFileProvider.APK_URI);
                fallback.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
                SwitchOverlayService.startExternalActivity(ctx, fallback);
            } catch (Throwable second) {
                reportStatus(api, targetCode, "error", 0, "无法拉起系统安装器");
            }
        }
    }

    public static void reportInstallationResult(Context context, final ApiClient api, final int localVersionCode) {
        final SharedPreferences prefs = context.getSharedPreferences("lx04_study_cfg", Context.MODE_PRIVATE);
        final int target = prefs.getInt("ota_pending_target", 0);
        if (target <= 0) return;
        final boolean success = localVersionCode >= target;
        new Thread(new Runnable() {
            @Override public void run() {
                try {
                    api.snapshot().reportOtaStatus(target, success ? "success" : "error", success ? 100 : 0,
                            success ? "安装完成并进入新版本" : "安装未完成，当前仍为旧版本");
                    prefs.edit().remove("ota_pending_target").apply();
                } catch (Exception ignored) {
                    return;
                }
                if (success) {
                    new File(context.getCacheDir(), "ota_update.apk").delete();
                    new File(context.getCacheDir(), "ota_update.apk.part").delete();
                }
            }
        }, "LX04-OTA-Result").start();
    }
}
