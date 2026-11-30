#!/usr/bin/env bash
set -euo pipefail

ANDROID_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$ANDROID_DIR")"
SOURCE_SET=noWakeModel
APK_NAME=lx04-study-launcher.apk
case "$#" in
  0) ;;
  1)
    case "$1" in
      --with-wake-model)
        SOURCE_SET=wakeModel
        APK_NAME=lx04-study-launcher-with-wake-model.apk
        ;;
      -h|--help)
        echo "Usage: $0 [--with-wake-model]"
        exit 0
        ;;
      *) echo "Usage: $0 [--with-wake-model]" >&2; exit 2 ;;
    esac
    ;;
  *) echo "Usage: $0 [--with-wake-model]" >&2; exit 2 ;;
esac

SDK_ROOT="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
if [[ -z "$SDK_ROOT" ]]; then
  echo 'Set ANDROID_HOME to the Android SDK directory. See the Android build section in README.md.' >&2
  exit 1
fi

BUILD_TOOLS="$SDK_ROOT/build-tools/34.0.0"
PLATFORM_JAR="$SDK_ROOT/platforms/android-27/android.jar"
D8="$SDK_ROOT/cmdline-tools/22.0/bin/d8"
if [[ ! -x "$D8" && -f "$SDK_ROOT/cmdline-tools/latest/source.properties" ]] &&
    grep -Fxq 'Pkg.Revision=22.0' "$SDK_ROOT/cmdline-tools/latest/source.properties"; then
  D8="$SDK_ROOT/cmdline-tools/latest/bin/d8"
fi
if [[ ! -x "$D8" ]]; then
  echo 'Missing the pinned D8. Install cmdline-tools;22.0 with sdkmanager.' >&2
  exit 1
fi
for tool in aapt2 zipalign apksigner; do
  if [[ ! -x "$BUILD_TOOLS/$tool" ]]; then
    echo "Missing Android build tool $tool. Install build-tools;34.0.0 with sdkmanager." >&2
    exit 1
  fi
done
if [[ ! -f "$PLATFORM_JAR" ]]; then
  echo 'Missing Android 27 platform. Install platforms;android-27 with sdkmanager.' >&2
  exit 1
fi

MAIN_DIR="$ANDROID_DIR/app/src/main"
BUILD_DIR="$ANDROID_DIR/build"
OUT_APK="$PROJECT_DIR/dist/$APK_NAME"
mkdir -p "$BUILD_DIR" "$(dirname "$OUT_APK")"
WORK_DIR="$(mktemp -d "$BUILD_DIR/apk.XXXXXX")"
trap 'rm -rf "$WORK_DIR"' EXIT
mkdir -p "$WORK_DIR"/{gen,classes,dex,assets}
for asset in "$MAIN_DIR/assets/"*; do
  [[ -e "$asset" && "$(basename "$asset")" != kws ]] || continue
  cp -R "$asset" "$WORK_DIR/assets/"
done
mkdir -p "$WORK_DIR/assets/curriculum" "$WORK_DIR/assets/licenses"
cp "$PROJECT_DIR/server/internal/curriculum/data/chinese.json" "$WORK_DIR/assets/curriculum/chinese.json"
cp "$PROJECT_DIR/LICENSE" "$PROJECT_DIR/THIRD_PARTY_NOTICES.md" "$WORK_DIR/assets/licenses/"
CLASSPATH="$PLATFORM_JAR"
DEX_INPUTS=("$WORK_DIR/app.jar")
if [[ "$SOURCE_SET" == wakeModel ]]; then
  python3 "$ANDROID_DIR/prepare_dependencies.py" "$WORK_DIR"
  SHERPA_JAR="$WORK_DIR/runtime/sherpa-onnx.jar"
  KOTLIN_JAR="$WORK_DIR/runtime/kotlin-stdlib.jar"
  CLASSPATH="$CLASSPATH:$SHERPA_JAR:$KOTLIN_JAR"
  DEX_INPUTS+=("$SHERPA_JAR" "$KOTLIN_JAR")
fi

echo '==> Compiling resources'
"$BUILD_TOOLS/aapt2" compile --dir "$MAIN_DIR/res" -o "$WORK_DIR/res.zip"
"$BUILD_TOOLS/aapt2" link \
  -o "$WORK_DIR/unsigned.apk" \
  -I "$PLATFORM_JAR" \
  --manifest "$MAIN_DIR/AndroidManifest.xml" \
  -A "$WORK_DIR/assets" \
  --java "$WORK_DIR/gen" \
  --min-sdk-version 26 \
  --target-sdk-version 27 \
  "$WORK_DIR/res.zip"

echo '==> Compiling Java and generating DEX'
JAVA_FILES=()
while IFS= read -r -d '' java_file; do
  JAVA_FILES+=("$java_file")
done < <(find "$MAIN_DIR/java" "$ANDROID_DIR/app/src/$SOURCE_SET/java" "$WORK_DIR/gen" -name '*.java' -print0)
javac --release 8 -encoding UTF-8 -cp "$CLASSPATH" \
  -d "$WORK_DIR/classes" "${JAVA_FILES[@]}"
jar cf "$WORK_DIR/app.jar" -C "$WORK_DIR/classes" .
"$D8" --min-api 26 --lib "$PLATFORM_JAR" --output "$WORK_DIR/dex" \
  "${DEX_INPUTS[@]}"

echo '==> Packaging and signing the APK'
(cd "$WORK_DIR/dex" && zip -q "$WORK_DIR/unsigned.apk" classes*.dex)
if [[ "$SOURCE_SET" == wakeModel ]]; then
  (cd "$WORK_DIR/stage" && zip -q "$WORK_DIR/unsigned.apk" lib/armeabi-v7a/*.so)
fi
"$BUILD_TOOLS/zipalign" -f -p 4 "$WORK_DIR/unsigned.apk" "$WORK_DIR/aligned.apk"
if [[ -n "${STUDYHUB_APK_KEYSTORE:-}" ]]; then
  : "${STUDYHUB_APK_KEY_ALIAS:?Set STUDYHUB_APK_KEY_ALIAS for release signing}"
  : "${STUDYHUB_APK_STORE_PASSWORD:?Set STUDYHUB_APK_STORE_PASSWORD for release signing}"
  export STUDYHUB_APK_STORE_PASSWORD
  export STUDYHUB_APK_KEY_PASSWORD="${STUDYHUB_APK_KEY_PASSWORD:-$STUDYHUB_APK_STORE_PASSWORD}"
  KEYSTORE="$STUDYHUB_APK_KEYSTORE"
  SIGNING_ARGS=(--ks-key-alias "$STUDYHUB_APK_KEY_ALIAS" --ks-pass env:STUDYHUB_APK_STORE_PASSWORD --key-pass env:STUDYHUB_APK_KEY_PASSWORD)
else
  KEYSTORE="$ANDROID_DIR/debug.keystore"
  SIGNING_ARGS=(--ks-key-alias lx04study --ks-pass pass:android --key-pass pass:android)
  if [[ ! -f "$KEYSTORE" ]]; then
    (umask 077
      keytool -genkeypair -keystore "$WORK_DIR/debug.keystore" -storepass android -keypass android \
        -alias lx04study -keyalg RSA -keysize 2048 -validity 10000 -dname 'CN=StudyHub Local Build'
      # Parallel variant builds share the first completed keystore.
      ln "$WORK_DIR/debug.keystore" "$KEYSTORE" 2>/dev/null || test -f "$KEYSTORE")
  fi
fi
"$BUILD_TOOLS/apksigner" sign --ks "$KEYSTORE" "${SIGNING_ARGS[@]}" \
  --v4-signing-enabled false --out "$WORK_DIR/signed.apk" "$WORK_DIR/aligned.apk"
"$BUILD_TOOLS/apksigner" verify "$WORK_DIR/signed.apk"
mv "$WORK_DIR/signed.apk" "$OUT_APK"
echo "Built $OUT_APK"
