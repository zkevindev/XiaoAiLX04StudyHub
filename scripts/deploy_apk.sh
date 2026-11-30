#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
"$ROOT_DIR/android/build.sh"

APK="$ROOT_DIR/dist/lx04-study-launcher.apk"
echo "==> Installing APK with runtime permissions granted..."
adb install -r -g "$APK"

echo "==> Re-binding default HOME launcher..."
adb shell cmd package set-home-activity com.lx04.study/.MainActivity

echo "==> Granting overlay & wireless OTA install permissions..."
adb shell appops set com.lx04.study SYSTEM_ALERT_WINDOW allow || true
adb shell appops set com.lx04.study REQUEST_INSTALL_PACKAGES allow || true

echo "==> Launching LX04 Study Launcher..."
adb shell am start -n com.lx04.study/.MainActivity
echo "Done!"
