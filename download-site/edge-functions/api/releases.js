// Public release metadata only. No application credentials or deploy token are needed here.
const MANIFEST_URL = 'https://cnb.cool/yanzhiming/keytop-helper/-/releases/latest/download/update.json'
const MAX_BYTES = 256 * 1024

function json(data, status = 200, extra = {}) {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      'Cache-Control': 'no-store',
      'X-Content-Type-Options': 'nosniff',
      ...extra
    }
  })
}

export default async function onRequest({ request }) {
  if (!['GET', 'HEAD'].includes(request.method)) {
    return json({ error: 'Method not allowed' }, 405, { Allow: 'GET, HEAD' })
  }
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 10000)
  try {
    // The upstream address is fixed; request parameters cannot turn this into an open proxy.
    const upstream = await fetch(`${MANIFEST_URL}?t=${Date.now()}`, {
      redirect: 'follow',
      signal: controller.signal
    })
    if (!upstream.ok || !upstream.body) throw new Error('Upstream unavailable')
    const reader = upstream.body.getReader()
    const chunks = []
    let length = 0
    try {
      for (;;) {
        const { done, value } = await reader.read()
        if (done) break
        length += value.byteLength
        if (length > MAX_BYTES) {
          await reader.cancel()
          throw new Error('Manifest too large')
        }
        chunks.push(value)
      }
    } finally {
      reader.releaseLock()
    }
    const bytes = new Uint8Array(length)
    let offset = 0
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.byteLength }
    const data = JSON.parse(new TextDecoder().decode(bytes))
    if (data.schema !== 1 || !/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(data.version) || !Array.isArray(data.files) || data.files.length > 64) {
      throw new Error('Invalid release manifest')
    }
    const response = json(data)
    return request.method === 'HEAD' ? new Response(null, { headers: response.headers }) : response
  } catch {
    // The browser already falls back to its bundled, last known release snapshot.
    return json({ error: '暂时无法获取最新版本，请稍后重试' }, 502)
  } finally {
    clearTimeout(timer)
  }
}
