# 科拓酒店停车台账助手下载站

Vue 3 + Naive UI + Vite 子项目，正式站点地址为 https://kthelper.atour.life，EdgeOne 项目名为 `keytop-helper`。

## 本地运行

```sh
npm --prefix download-site ci
npm --prefix download-site run dev
```

默认地址为 http://127.0.0.1:5180。`npm --prefix download-site test` 检查版本查询接口，`npm --prefix download-site run build` 生成完整部署目录 `download-site/dist/`。

构建前从应用仓库公开 Release 下载 `update.json` 并更新版本快照；构建后自动复制 Edge Functions 和 `edgeone.json`，部署目录包含：

```text
dist/
  index.html
  assets/
  edgeone.json
  package.json
  edge-functions/api/releases.js
```

`node_modules/`、`dist/`、`.edgeone/` 和本地环境文件均不提交 Git。

## 推送自动发布

CNB 读取仓库根目录的 `.cnb.yml`，不单独读取子目录中的 CI 文件。

- 推送 `main`：独立执行 `deploy-download-site`，安装锁定的依赖、检查接口、构建下载页，然后发布到 EdgeOne `keytop-helper` 的 `production` 环境。
- `main` 手动触发：同时运行原有应用检查和下载站发布，可用于重新部署。
- Pull Request 和其他分支：保留原有应用检查，不发布生产站点，也不向 PR 注入 EdgeOne 密钥。
- 应用标签发布流程不变。两个主分支流水线并行，下载站不等待 Go、Android 或 Windows 安装包构建。
- 连续推送时只保留最新的下载站发布流水线，防止较旧构建覆盖新版。

部署阶段沿用用户指定示例的共享密钥引用：

```text
https://cnb.cool/FlatpakCN/EO-Token/-/blob/21db62e044e663ead92fd2d825648a38bbe9dd8e/Flatpak-Website.yml
```

该文件需要提供 `EO_SECRET`。密钥仅对发布阶段有效，不参与 Vite 构建，不复制进 `dist` 或公开仓库。密钥仓库须允许 `yanzhiming/keytop-helper` 引用它；若 CI 报引用权限或镜像授权错误，应在该密钥文件的访问策略中授权此仓库和部署镜像。轮换密钥或更新私密文件版本后，相应更新根 CI 的引用。

Node 构建镜像与官方 `tencentcom/deploy-eopages` 发布镜像均固定镜像摘要。发布命令为：

```sh
edgeone pages deploy ./download-site/dist -n keytop-helper -t "$EO_SECRET" -e production
```

## 最新版本与下载链接

生产环境的 `/api/releases` 由 Edge Functions 在服务端读取公开的 CNB 更新清单，避免浏览器跨域和一次性签名下载地址的问题。新应用 Release 发布后，下载页可直接获取新版本，不必等待下次网站构建。

接口只允许 GET/HEAD，固定上游地址，设置请求超时、响应大小限制和格式验证；上游故障时前端使用构建时的版本快照。接口不需要 CNB 私有令牌，也不会代理应用配置。

## 域名

首次部署成功后，在 EdgeOne `keytop-helper` 项目中绑定 `kthelper.atour.life`，并按控制台给出的实际目标设置 DNS CNAME。仓库 CI 不创建 DNS 记录；已绑定的域名会继续指向后续生产部署。

参考：

- [用户提供的 CNB 配置](https://cnb.cool/FlatpakCN/Flatpak-Website/-/blob/main/.cnb.yml)
- [CNB 流水线语法](https://docs.cnb.cool/zh/build/grammar.html)
- [EdgeOne CLI](https://pages.edgeone.ai/document/edgeone-cli)
- [Edge Functions 路由](https://pages.edgeone.ai/document/edge-functions)
