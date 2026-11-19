#!/bin/sh
# Test APK is separate from the application and signed with the same local key.
set -eu
: "${ANDROID_HOME:?Set ANDROID_HOME}"
: "${KEYTOP_ANDROID_KEYSTORE:?Set local release keystore path}"
: "${KEYTOP_ANDROID_PASSWORD_FILE:?Set local password file path}"
tools="$ANDROID_HOME/build-tools/36.0.0"
platform="$ANDROID_HOME/platforms/android-36/android.jar"
build=android/build/smoke
mkdir -p "$build/classes"
"$tools/aapt2" link -I "$platform" --manifest android/tests/AndroidManifest.xml -o "$build/base.apk"
javac -encoding UTF-8 -source 8 -target 8 -bootclasspath "$platform:$tools/core-lambda-stubs.jar" -d "$build/classes" android/tests/SmokeTest.java
jar cf "$build/classes.jar" -C "$build/classes" .
"$tools/d8" --min-api 26 --lib "$platform" --output "$build/dex.zip" "$build/classes.jar"
python3 - "$build" <<'PY'
import sys,zipfile,pathlib
root=pathlib.Path(sys.argv[1])
with zipfile.ZipFile(root/'raw.apk','w') as out:
 for name in ['base.apk','dex.zip']:
  with zipfile.ZipFile(root/name) as source:
   for entry in source.infolist():out.writestr(entry,source.read(entry.filename))
PY
"$tools/zipalign" -f 4 "$build/raw.apk" "$build/aligned.apk"
"$tools/apksigner" sign --ks "$KEYTOP_ANDROID_KEYSTORE" --ks-key-alias keytop-helper --ks-pass "file:$KEYTOP_ANDROID_PASSWORD_FILE" --out "$build/test.apk" "$build/aligned.apk"
adb install --no-incremental -r "$build/test.apk"
adb shell am instrument -w life.atour.kthelper.test/life.atour.kthelper.test.SmokeTest | tee "$build/result.txt"
mkdir -p artifacts
adb pull /sdcard/Download/keytop-smoke-keyboard.png artifacts/android-waydroid-keyboard.png
adb shell rm /sdcard/Download/keytop-smoke-keyboard.png
rg 'KEYTOP_SMOKE_OK' "$build/result.txt"
adb uninstall life.atour.kthelper.test
