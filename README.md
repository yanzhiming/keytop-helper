# 科拓酒店停车台账助手

Go 本地后端、内置 SQLite、Vue 3 / Naive UI 网页。原生控制窗口负责端口、重启、退出和登录自启动，其他业务设置全部在网页中完成。

作者：Siem <yan@zhiming.xyz>（与 Git 提交者信息一致）。

## 使用

从仓库 Release 下载对应平台的 ZIP 并解压：Windows 运行 parking-ledger.exe，Linux 运行 ./parking-ledger，macOS 打开“科拓酒店停车台账助手.app”。默认访问 http://127.0.0.1:8721/。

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

settings.json 保存网页设置和端口；config.json 为兼容的基础配置；data/ledger.sqlite 为主台账；data/backups 与 data/logs 分别保存备份和日志。更新程序保留这些目录。首次启动会生成默认配置，config.example.json 仅提供无凭证示例。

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

## 开发与构建

后端需要 Go >= 1.26；Node.js 仅用于前端开发/构建，不是部署依赖。仓库不包含 Node.js 后端。

```sh
npm --prefix web-src ci
npm run test:web
npm run build
node scripts/frontend-notices.mjs
go test -race ./...
go vet ./...
go run ./cmd/build -version 1.2.0
```

先构建前端再执行 Go 检查，Go embed 会嵌入生成的 web/。CGO_ENABLED=0 交叉编译，不需要 MinGW 或目标系统 SDK。输出六组 Windows / Linux / macOS、amd64 / arm64 程序、ZIP 与 dist/SHA256SUMS；指定单目标可用 -targets windows/amd64。

Linux 图形版依赖系统 glibc/libdl 与 GTK 3，托盘桥接库可选；目前不提供 musl/Alpine 版本。Windows/macOS 构建仍需真机验收，发行包未做代码签名/公证。

## CNB CI 和发版

.cnb.yml 使用 [CNB 云原生构建](https://docs.cnb.cool/zh/build/intro.html)：

- push / pull_request / 手动触发：前端测试与构建、Go 竞态测试、go vet、Linux 构建检查。
- 推送 v* 标签：重新检查、交叉编译六个平台，创建 Release，上传 ZIP 与 SHA256SUMS。
- 使用流水线临时仓库凭证，不在代码中存储发布 Token；附件仅按 dist/*.zip 与 dist/SHA256SUMS 白名单上传。

```sh
git tag -a v1.2.0 -m "Release v1.2.0"
git push origin v1.2.0
```

标签发版前先确认对应提交的检查通过。发行说明见 RELEASE_NOTES.md。
