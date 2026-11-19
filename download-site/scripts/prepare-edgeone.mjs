import { cp, copyFile, access, writeFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const root = new URL('../', import.meta.url)
await access(new URL('dist/index.html', root))
await cp(new URL('edge-functions/', root), new URL('dist/edge-functions/', root), { recursive: true })
await copyFile(new URL('edgeone.json', root), new URL('dist/edgeone.json', root))
// The manual-upload CLI expects package metadata beside the function folder.
// A minimal manifest prevents it from rerunning this source project's build hooks.
await writeFile(new URL('dist/package.json', root), JSON.stringify({ name: 'keytop-helper-download-deploy', private: true, type: 'module' }, null, 2) + '\n')
console.log(`[edgeone] 已准备静态页面和版本查询接口：${fileURLToPath(new URL('dist/', root))}`)
