package com.lx04.study;

import android.content.Context;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.os.Build;
import android.provider.Settings;
import android.util.DisplayMetrics;

import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.NetworkInterface;
import java.util.Enumeration;
import java.util.UUID;

/**
 * Collects hardware, app version, and local LAN IP metadata for multi-device registration.
 */
final class DeviceMeta {
    private DeviceMeta() {}

    static void populate(Context ctx, ApiClient api) {
        if (ctx == null || api == null) return;
        String deviceId = resolveDeviceId(ctx);
        String manufacturer = Build.MANUFACTURER == null ? "" : Build.MANUFACTURER.trim();
        String model = Build.MODEL == null ? "LX04" : Build.MODEL.trim();
        String fullModel = (!manufacturer.isEmpty() && !model.toLowerCase().startsWith(manufacturer.toLowerCase()))
                ? (manufacturer + " " + model) : model;
        String androidVer = Build.VERSION.RELEASE == null ? "" : Build.VERSION.RELEASE;
        String appVer = "";
        int appCode = 0;
        try {
            PackageInfo pi = ctx.getPackageManager().getPackageInfo(ctx.getPackageName(), 0);
            appVer = pi.versionName == null ? "" : pi.versionName;
            appCode = pi.versionCode;
        } catch (Exception ignored) { }

        String screen = "";
        try {
            DisplayMetrics dm = ctx.getResources().getDisplayMetrics();
            if (dm != null) screen = dm.widthPixels + "x" + dm.heightPixels;
        } catch (Exception ignored) { }

        api.setDeviceMeta(deviceId, fullModel, androidVer, appVer, appCode, resolveLocalIp(), screen);
    }

    static String resolveLocalIp() {
        try {
            Enumeration<NetworkInterface> ifaces = NetworkInterface.getNetworkInterfaces();
            while (ifaces != null && ifaces.hasMoreElements()) {
                NetworkInterface iface = ifaces.nextElement();
                if (iface == null || iface.isLoopback() || !iface.isUp()) continue;
                Enumeration<InetAddress> addrs = iface.getInetAddresses();
                while (addrs != null && addrs.hasMoreElements()) {
                    InetAddress addr = addrs.nextElement();
                    if (addr instanceof Inet4Address && !addr.isLoopbackAddress()) {
                        return addr.getHostAddress();
                    }
                }
            }
        } catch (Exception ignored) { }
        return "";
    }

    private static String resolveDeviceId(Context ctx) {
        SharedPreferences sp = ctx.getSharedPreferences("lx04_study_cfg", Context.MODE_PRIVATE);
        String saved = sp.getString("device_id", "");
        if (saved != null && !saved.trim().isEmpty()) return saved.trim();
        String id = "";
        try {
            String aid = Settings.Secure.getString(ctx.getContentResolver(), Settings.Secure.ANDROID_ID);
            if (aid != null && aid.length() >= 8 && !"9774d56d682e549c".equalsIgnoreCase(aid)) {
                id = "lx04-" + aid;
            }
        } catch (Exception ignored) { }
        if (id.isEmpty()) {
            id = "lx04-" + UUID.randomUUID().toString().replace("-", "").substring(0, 12);
        }
        sp.edit().putString("device_id", id).apply();
        return id;
    }
}
