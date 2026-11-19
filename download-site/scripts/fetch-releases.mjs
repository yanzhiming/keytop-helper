// 从 CNB Releases 的 latest 更新清单拉取最新版本与资源信息，
// 生成供前端离线兜底使用的本地快照。构建和开发启动时自动运行。
import { writeFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'

const REPO_BASE = 'https://cnb.cool/yanzhiming/keytop-helper'
const MANIFEST_URL = `${REPO_BASE}/-/releases/latest/download/update.json`
const OUTPUT = resolve(dirname(fileURLToPath(import.meta.url)), '../src/data/releases-snapshot.json')

async function main() {
  const response = await fetch(`${MANIFEST_URL}?t=${Date.now()}`, { cache: 'no-store' })
  if (!response.ok) {
    throw new Error(`获取更新清单失败：HTTP ${response.status}`)
  }
  const data = await response.json()
  const version = typeof data?.version === 'string' ? data.version.replace(/^v/, '') : ''
  if (!version || !Array.isArray(data.files)) {
    throw new Error('更新清单格式无效')
  }

  const snapshot = {
    version,
    files: data.files.filter(
      (f) => f && typeof f.name === 'string' && typeof f.os === 'string' && typeof f.arch === 'string' && typeof f.kind === 'string'
    ),
    fetchedAt: new Date().toISOString()
  }
  await writeFile(OUTPUT, JSON.stringify(snapshot, null, 2) + '\n', 'utf8')
  console.log(`[releases] 已同步 v${version}，共 ${snapshot.files.length} 个资源`)
}

main().catch((error) => {
  console.error('[releases] 同步失败：', error?.message || error)
  process.exit(1)
})
