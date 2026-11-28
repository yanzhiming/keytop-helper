#!/bin/sh
# Minimal reproducible Linux x86_64 SDK for cmd/build-android. No Android Studio.
set -eu
: "${ANDROID_HOME:?Set ANDROID_HOME to a build-only SDK directory}"
mkdir -p "$ANDROID_HOME/.downloads" "$ANDROID_HOME/platforms" "$ANDROID_HOME/build-tools" "$ANDROID_HOME/ndk"
fetch() {
    filename=$1 checksum=$2 destination=$3 unpacked=$4
    [ ! -d "$destination" ] || return 0
    archive="$ANDROID_HOME/.downloads/$filename"
    if ! [ -f "$archive" ] || ! printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c - >/dev/null 2>&1; then
        rm -f "$archive"
        # Tencent Cloud mirror first, official repository as fallback; sha256 decides which copy is kept.
        for base in "https://mirrors.cloud.tencent.com/AndroidSDK" "https://dl.google.com/android/repository"; do
            if curl -fL --retry 2 --connect-timeout 15 -o "$archive" "$base/$filename" &&
               printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c - >/dev/null 2>&1; then
                break
            fi
            rm -f "$archive"
        done
    fi
    printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c -
    work=$(mktemp -d "$ANDROID_HOME/.downloads/unpack.XXXXXX")
    unzip -q "$archive" -d "$work"
    mv "$work/$unpacked" "$destination"
    rmdir "$work"
}
fetch platform-36_r02.zip 37607369a28c5b640b3a7998868d45898ebcb777565a0e85f9acf36f29631d2e "$ANDROID_HOME/platforms/android-36" android-36
fetch build-tools_r36_linux.zip 5d9ac77fb6ff43d9da518a337b4fcf8f9097113df531d99ccefe80ef7ce8250b "$ANDROID_HOME/build-tools/36.0.0" android-16
fetch android-ndk-r27d-linux.zip 601246087a682d1944e1e16dd85bc6e49560fe8b6d61255be2829178c8ed15d9 "$ANDROID_HOME/ndk/27.3.13750724" android-ndk-r27d
