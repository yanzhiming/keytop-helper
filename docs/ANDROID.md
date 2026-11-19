# 安卓独立版

包名固定为 `life.atour.kthelper`，Android 8.0/API 26 起；提供 ARM64 手机与 x86_64/Waydroid 两种 APK。系统 WebView + 原生 Java Activity，不打包 Chromium、Node.js、Compose 或桌面控制窗口。

Go 通过固定版本 gomobile 生成 JNI 库，直接运行同一套后端、SQLite 和嵌入网页。安卓使用经 NDK 编译并内置的 SQLite（mattn/go-sqlite3），规避安卓对部分旧系统调用的限制；桌面继续使用纯 Go SQLite 驱动。数据库结构和业务逻辑保持一致，CI 分别验证两个驱动。进程首次启动随机选择 127.0.0.1 端口，并生成私有会话令牌；WebView 初始请求设置 HttpOnly/SameSite Cookie，其他应用不能只凭本机地址读取台账。网页仅允许本地资源和接口，外部 HTTPS 链接交给系统浏览器。

- 网页顶部“扫码配置”直接调用相机读取配置二维码；重新加载、手动检查更新和关于（作者、版本、包名、仓库及开源许可）移至“设置 → 基本设置 → 应用信息与更新”。
- 无开机启动、服务重启、后台自动安装或安装权限。
- 车牌复制与粘贴使用系统剪贴板；设置备份、台账 CSV 导出和备份上传使用系统文档选择器，不要求全盘存储权限。
- 首次配置支持扫描桌面端生成的加密配置二维码，也可选择二维码图片；详见[二维码首配](CONFIG_SHARING.md)。相机权限仅扫码时申请，拒绝后仍能选择图片。
- 业务设置仍在网页完成。安卓数据位于应用私有文件目录，不会自动复制电脑账号或台账；可通过带密码的 `.plbackup` 导入配置。
- 安卓可能暂停或终止后台进程；重新打开后继续待补写队列。已发出但没有明确结果的抵扣保留为待核实，不自动重复抵扣。
- 更新从公开 CNB Release 的 `update.json` 选择本机架构的 APK。手动下载后校验大小、SHA256、包名、版本及与已安装应用相同的签名；用户保存 APK 后从文件管理器安装。覆盖升级保留数据，卸载会删除应用私有数据。

## 构建

需要 Go >= 1.26、JDK 17+（提供 java/javac/jar）、Android SDK 36、Build Tools 36.0.0、NDK r27d。Linux x86_64 可使用 `scripts/android-sdk.sh` 下载官方固定版本并验证校验和。SDK 使用须遵守 [Android SDK 许可](https://developer.android.com/studio/terms)。已安装 Android Studio 的环境可直接设置对应 SDK 路径，不需要运行准备脚本。

```sh
export ANDROID_HOME="$HOME/.cache/keytop-android-sdk"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.3.13750724"
scripts/android-sdk.sh
npm --prefix frontend ci
npm run build
node scripts/frontend-notices.mjs
# 仅编译验证，不产生可安装的签名包：
go run ./cmd/build-android -version 0.0.0 -unsigned
# 正式安装包；密码通过文件传递，不出现在命令行：
go run ./cmd/build-android -version 1.2.6 \
  -keystore /private/path/android-release.jks \
  -password-file /private/path/android-release.password
```

输出 `dist/keytop-helper-android-arm64.apk` 和 `dist/keytop-helper-android-amd64.apk`。可以 `-arch arm64` 只编译手机版本。没有 Gradle 下载链；使用 SDK 的 aapt2、javac、d8、zipalign 和 apksigner，并生成第三方许可。JNI 库按 16 KB 页面对齐。

## 签名与发行

正式签名密钥需要固定保存，后续 APK 才能覆盖安装。请保管好本机私有签名文件和密码；`.gitignore` 排除了签名文件，公开应用仓库不包含密钥。

推送 `v*` 发版标签后，CI 从用户配置的私密密钥仓库导入 `KEYTOP_ANDROID_KEYSTORE_B64` 和 `KEYTOP_ANDROID_KEYSTORE_PASSWORD`，在权限受限的临时目录中生成签名文件，对 ARM64/amd64 APK 签名，合并同一次桌面构建的 `update.json` 并重建 `SHA256SUMS`，最后上传 Release。任务结束清理临时签名文件；普通主分支推送和手动触发只发布下载站，PR 不构建应用或读取签名密钥。

需要本机手动发行时，先执行 `go run ./cmd/build -version 1.2.6 -windows-installer`，再执行上面的安卓签名构建并添加 `-merge-manifest`。合并前要求桌面与安卓版本一致。所有附件和校验清单必须来自同一组对应构建，避免混用 CI 与本机产生的不同二进制哈希。

## 前端新版本提醒

安卓和桌面浏览器都会在页面顶部展示新版本号，基本设置中显示当前版本及手动检查按钮。元数据检查每 6 小时执行一次，不下载应用、不改变自动安装授权。安卓“下载更新”进入原生手动更新流程，继续验证 APK 大小、SHA256、包名、版本和签名；桌面浏览器提供运行后端所在系统与架构的对应安装包。

## Waydroid

```sh
waydroid app install dist/keytop-helper-android-amd64.apk
waydroid app launch life.atour.kthelper
```

需要调试日志时，连接 Waydroid 显示的 IP，并在系统授权对话框中允许 ADB；正式包不启用 WebView 远程调试或 Android debuggable。

本机 Waydroid 可执行 `scripts/android-smoke-test.sh` 做实际运行测试（另需 Python 3、ripgrep 和已授权的 ADB）。设置 `KEYTOP_ANDROID_KEYSTORE`、`KEYTOP_ANDROID_PASSWORD_FILE` 及 `ANDROID_HOME`，先安装当前正式 APK，再将模拟器调为手机竖屏。测试程序使用同签名单独的 instrumentation APK，不启用正式应用调试。它验证本机启动、首次配置锁定、加密备份/恢复、句子和分隔符粘贴、非法粘贴拒绝以及虚拟键盘，并恢复原来的空配置；只在未配置的测试实例运行，不能用于已有业务配置的实例。测试不提交抵扣。
