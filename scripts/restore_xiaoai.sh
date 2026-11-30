#!/usr/bin/env bash
set -euo pipefail

echo "==> Re-enabling stock Xiaomi launcher services..."
adb shell pm enable com.xiaomi.micolauncher || true
adb shell pm enable com.xiaomi.mico.mqtt.service.application || true
adb shell cmd package set-home-activity com.xiaomi.micolauncher/.Launcher || true
adb shell am start -n com.xiaomi.micolauncher/.Launcher
echo "Stock Xiaomi launcher restored."
