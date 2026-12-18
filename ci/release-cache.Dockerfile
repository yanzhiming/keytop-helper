FROM golang:1.27-bookworm@sha256:4fa7c968ba93f1635670522dbb01a2c78150443e1385746924566079f36570ea

ENV GOTOOLCHAIN=local \
    GOPROXY=https://goproxy.cn,https://goproxy.io,direct \
    ANDROID_HOME=/root/.cache/keytop-android-sdk \
    ANDROID_NDK_HOME=/root/.cache/keytop-android-sdk/ndk/27.3.13750724

RUN sed -ri 's@deb\.debian\.org@mirrors.cloud.tencent.com@g' /etc/apt/sources.list.d/*.sources /etc/apt/sources.list 2>/dev/null || true \
 && apt-get update \
 && apt-get install -y --no-install-recommends nsis default-jdk-headless unzip curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*

COPY scripts/android-sdk.sh /tmp/android-sdk.sh
RUN sh /tmp/android-sdk.sh

COPY go.mod go.sum ./
RUN go mod download
