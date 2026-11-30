#!/usr/bin/env bash
set -euo pipefail

echo "==> Setting com.lx04.study as default HOME launcher..."
adb shell cmd package set-home-activity com.lx04.study/.MainActivity

echo "==> Disabling stock Xiaomi launcher & background services (frees ~365MB RAM)..."
adb shell pm disable-user --user 0 com.xiaomi.micolauncher || true
adb shell pm disable-user --user 0 com.xiaomi.mico.mqtt.service.application || true
adb shell pm disable-user --user 0 com.xiaomi.smarthome || true

adb shell am start -n com.lx04.study/.MainActivity
echo "Study mode enabled! Run scripts/restore_xiaoai.sh anytime to restore stock launcher."
