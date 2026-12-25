# 科拓酒店停车台账助手

Go 本地后端、内置 SQLite、Vue 3 / Naive UI 网页。原生控制窗口负责端口、重启、退出和登录自启动，其他业务设置全部在网页中完成。

作者：Siem <yan@zhiming.xyz>（与 Git 提交者信息一致）。控制窗口底部显示当前构建版本。

## 使用

官网：<https://kthelper.atour.life/>

从[官网](https://kthelper.atour.life/)下载对应平台的安装包：Windows 推荐运行 `parking-ledger-windows-<架构>-setup.exe`，按当前用户安装，无需管理员权限。Linux/macOS 下载 ZIP 并解压，分别运行 ./parking-ledger 或“科拓酒店停车台账助手.app”。默认访问 http://127.0.0.1:8721/。Windows 仍保留便携 ZIP。

安卓独立版包名 `life.atour.kthelper`，内置同一套 Go 后端、SQLite 和网页，使用手机系统 WebView；无需连接电脑。支持 Android 8.0 以上 ARM64 手机及 x86_64/Waydroid。安装、签名与本机构建见 [安卓说明](docs/ANDROID.md)。

首次启动弹出配置对话框；配置科拓账号、停车场、抵扣券与登记人后解锁台账和表单。飞书连接、字段对应、平台地址、超时和库存提醒也可在网页设置。端口默认 8721，修改控制窗口输入框后点重启服务保存并生效。

Windows 最小化到托盘。Linux 使用系统 GTK 3，可用的 AppIndicator/XEmbed 托盘会提供恢复入口；不支持时最小化到任务栏。macOS 使用系统 AppKit 和菜单栏图标，禁用托盘时最小化到 Dock。不开机自启为默认值；勾选后在当前用户登录时最小化启动，不要求管理员权限。

台账按登记日期倒序，启动及每分钟更新飞书，刷新按钮主动读取云端，历史不设保留期限。筛选和详情从左侧展开；今日/全部/异常列宽一致，操作列固定右侧。详情与登记共用分格车牌、虚拟键盘、粘贴识别及无牌车编码输入；修正台账不会再次抵扣。

## 数据与参数

默认数据根目录：

| 系统 | 目录 |
| --- | --- |
| Windows | %APPDATA%\ParkingLedger |
| Linux | ~/.config/ParkingLedger（遵循 XDG_CONFIG_HOME） |
| macOS | ~/Library/Application Support/ParkingLedger |

settings.json 保存网页设置和端口；config.json 为兼容的基础配置；data/ledger.sqlite 为主台账；data/backups 与 data/logs 分别保存备份和日志。更新程序保留这些目录。首次启动会生成默认配置，configs/config.example.json 仅提供无凭证示例。

Windows 安装程序和卸载程序只管理程序文件、快捷方式及当前用户的安装登记；卸载保留台账、设置和备份。控制窗口的“自动更新”默认不勾选，仅 Windows 安装版可启用；启用后启动及每 6 小时检查最新正式版，校验安装包后等待当前抵扣保存并执行升级。也可手动检查及更新。Linux/macOS 和 Windows 便携版提供手动下载入口。更新信息来自公开仓库附件，无需配置 Token。

```sh
./parking-ledger --data-dir /path/to/config-root
./parking-ledger --no-browser
./parking-ledger --no-ui
./parking-ledger --no-tray
./parking-ledger --autostart enable
./parking-ledger --autostart disable
```

--port 可覆盖初始端口，窗口重启后会保存输入框端口。--start-minimized 用于登录时启动。--no-ui 适合无桌面服务；Windows GUI 程序的版本也可从 /api/status 查看。

程序仅监听 127.0.0.1，不按端口杀其他进程。退出和重启会等待已发出的抵扣落盘；中断的处理意图在下次启动转为待核实，不能自动重扣。旧 CSV/队列迁移仍受支持。复制数据库前停服或使用备份功能，不能遗漏运行中的 SQLite WAL。

## 设置备份

在“设置 → 备份恢复”下载 `.plbackup` 加密文件，导出时设置至少 8 位的备份密码。上传文件并输入相同密码即可恢复基本设置、停车平台和飞书台账配置（含账号、密钥及分表目录）。恢复保留本机窗口端口与台账；不会回退本机已存在的较新分表目录。详情见 [设置备份说明](docs/SETTINGS_BACKUP.md)。

## 项目目录

```text
cmd/parking-ledger/    Go 程序入口
cmd/build/             跨平台构建、许可证及发行包
cmd/build-android/     安卓 JNI、系统 WebView 壳及签名 APK 构建
internal/app/          后端业务、SQLite、飞书和原生控制窗口，含 Go 测试
internal/release/      版本比较、更新清单及第三方许可收集
mobile/                安卓 Go 绑定入口
android/app/src/       原生 Java Activity、WebView、手动更新及资源
packaging/windows/    当前用户 NSIS 安装/卸载脚本
branding/             各平台共用的用户原图、ICO 与 ICNS 图标
frontend/              Vue / Naive UI 前端与 Go 静态资源嵌入
  src/                 页面与组件
  shared/              前后端共用的车牌规则
  tests/               前端测试
  dist/                构建产物（不提交）
configs/               无凭证的配置示例
scripts/               前端许可证和安卓构建工具准备脚本
licenses/              构建所需的第三方许可证原文
docs/                  分表说明、发行说明
dist/                  跨平台发行包（不提交）
```

本地开发启动：`npm start` 或 `go run ./cmd/parking-ledger --data-dir .`。业务数据仍保存在原来的配置根目录，目录整理不迁移或覆盖台账。

## 飞书容量保护

收到飞书明确的记录数超限错误时，自动创建 `停车台账_<原表ID>_002` 等分表，复制配置中的九个业务字段并继续同步。历史表保留；台账汇总读取已登记的分表，修正写回记录原来所属表。分表目录、创建检查点及记录归属随 SQLite 持久化，重启不会从原表重新写起。

应用需要飞书创建数据表和读写字段的权限。权限不足、数据表数量用尽、账号总容量限制或限流时，记录留在本地待补写队列，在顶部通知和补写工作台显示处理原因；不会再次扣券，也不会自动删除历史。新建空表仍无法写入时停止继续建表。详见 [分表与恢复说明](docs/FEISHU_SHARDING.md)。台账车牌支持点击复制。PC 防窥只在鼠标悬浮台账时显示敏感值，键盘焦点不会解锁。正常成功记录锁定车牌；车牌缺失或格式异常可修正，房间号及修正原因可正常填写。

## 开发与构建

后端需要 Go >= 1.26；Node.js 仅用于前端开发/构建，不是部署依赖。仓库不包含 Node.js 后端。

```sh
npm --prefix frontend ci
npm run test:web
npm run build
node scripts/frontend-notices.mjs
go test -race ./...
go vet ./...
# 安装有 C 编译器时，额外验证安卓使用的 SQLite 驱动：
CGO_ENABLED=1 go test -race -tags sqlite_cgo ./internal/app
go run ./cmd/build -version 1.2.4 -windows-installer
```

先构建前端再执行 Go 检查，Go embed 会嵌入生成的 frontend/dist/。桌面程序使用 CGO_ENABLED=0 交叉编译，不需要 MinGW 或目标系统 SDK。输出六组 Windows / Linux / macOS、amd64 / arm64 程序、ZIP 与 dist/SHA256SUMS；指定单目标可用 -targets windows/amd64。`-windows-installer` 需要 NSIS 3，并额外生成两个 Windows 安装包和 `update.json`。安卓使用独立构建命令及 NDK，详见安卓说明。

Linux 图形版首次启动会登记当前用户的应用菜单入口，以便 Wayland 任务栏显示正确图标。图形版依赖系统 glibc/libdl 与 GTK 3，托盘桥接库可选；目前不提供 musl/Alpine 版本。Windows/macOS 构建仍需真机验收，发行包未做代码签名/公证。

## CNB CI 和发版

.cnb.yml 使用 [CNB 云原生构建](https://docs.cnb.cool/zh/build/intro.html)：

- 主分支 push：预构建前端依赖与发布工具链缓存镜像，并构建发布下载站到 EdgeOne；普通分支与 PR 不构建应用程序。
- 手动触发：只构建并发布下载站到 EdgeOne。
- 推送 v* 标签：复用预构建缓存镜像执行前端与 Go 检查，构建六组桌面程序、两个 Windows 安装包及两种架构安卓 APK，创建 Release，上传安装包、更新清单及校验文件。
- 安卓正式 APK 由发版 CI 从私密密钥仓库导入固定签名，在临时目录签名后清理；合并同版本桌面与安卓更新清单，公开仓库不包含私钥。
- 使用流水线临时仓库凭证，不在代码中存储发布 Token；附件采用明确白名单，业务配置与数据不参与打包。

```sh
git tag -a v1.2.6 -m "Release v1.2.6"
git push origin v1.2.6
```

标签发版前先确认对应提交的检查通过。发行说明见 docs/RELEASE_NOTES.md。

## 二维码首配

桌面端设置可生成停车平台和飞书台账的加密配置二维码，安卓扫码、输入分享密码并确认登记人后完成首次配置。二维码有效期 10 分钟，不分享台账记录或其他基本设置。详见[使用说明](docs/CONFIG_SHARING.md)。

页面顶部支持新版本提醒，“设置 → 基本设置 → 版本与更新”可手动检查；Windows、macOS、Linux 自动匹配安装包，安卓调用原生手动更新流程，版本提醒不会开启自动安装。

## 许可

[MITNC-1.0（MIT + NO CLAUDE License）](./LICENSE)
