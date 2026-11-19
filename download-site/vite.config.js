import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

import releasesHandler from './edge-functions/api/releases.js'

// Use the deployed EdgeOne handler in local development and preview as well.
function releasesApi() {
  const handler = async (req, res, next) => {
    const url = new URL(req.url || '/', 'http://localhost')
    if (url.pathname !== '/api/releases') return next()
    try {
      const response = await releasesHandler({ request: new Request(url, { method: req.method }) })
      res.statusCode = response.status
      for (const [key, value] of response.headers) res.setHeader(key, value)
      res.end(req.method === 'HEAD' ? undefined : await response.text())
    } catch {
      res.statusCode = 502
      res.setHeader('Content-Type', 'application/json; charset=utf-8')
      res.end(JSON.stringify({ error: '获取版本信息失败' }))
    }
  }
  return {
    name: 'releases-api',
    configureServer(server) { server.middlewares.use(handler) },
    configurePreviewServer(server) { server.middlewares.use(handler) }
  }
}

export default defineConfig({
  plugins: [vue(), releasesApi()],
  base: './',
  publicDir: 'public',
  build: {
    emptyOutDir: true
  },
  server: {
    host: '127.0.0.1',
    port: 5180
  }
})
