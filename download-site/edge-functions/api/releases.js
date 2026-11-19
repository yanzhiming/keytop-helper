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
      'X-Robots-Tag': 'noindex, nofollow, noarchive, nosnippet',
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
  let phase = 'UPSTREAM_FETCH'
  try {
    // The upstream address is fixed; request parameters cannot turn this into an open proxy.
    const upstream = await fetch(`${MANIFEST_URL}?t=${Date.now()}`, {
      redirect: 'follow',
      signal: controller.signal
    })
    phase = `UPSTREAM_HTTP_${upstream.status}`
    if (!upstream.ok || !upstream.body) throw new Error('Upstream unavailable')
    phase = 'MANIFEST_READ'
    const reader = upstream.body.getReader()
    const chunks = []
    let length = 0
    try {
      for (;;) {
        const { done, value } = await reader.read()
        if (done) break
        // EdgeOne may yield ArrayBuffer or string chunks, while Node yields Uint8Array.
        // Normalize all three before counting/copying; Uint8Array.set(ArrayBuffer) copies nothing.
        const chunk = typeof value === 'string'
          ? new Uint8Array(await new Response(value).arrayBuffer())
          : value instanceof ArrayBuffer
            ? new Uint8Array(value)
            : new Uint8Array(value.buffer, value.byteOffset, value.byteLength)
        length += chunk.byteLength
        if (length > MAX_BYTES) {
          phase = 'MANIFEST_TOO_LARGE'
          await reader.cancel()
          throw new Error('Manifest too large')
        }
        chunks.push(chunk)
      }
    } finally {
      reader.releaseLock()
    }
    const bytes = new Uint8Array(length)
    let offset = 0
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.byteLength }
    phase = 'INVALID_MANIFEST'
    // Native response decoding is available in the edge runtime as well as Node.
    const data = await new Response(bytes.buffer).json()
    if (data.schema !== 1 || !/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(data.version) || !Array.isArray(data.files) || data.files.length > 64) {
      throw new Error('Invalid release manifest')
    }
    const response = json(data)
    return request.method === 'HEAD' ? new Response(null, { headers: response.headers }) : response
  } catch {
    // The browser already falls back to its bundled, last known release snapshot.
    return json({ error: '暂时无法获取最新版本，请稍后重试', code: controller.signal.aborted ? 'UPSTREAM_TIMEOUT' : phase }, 502)
  } finally {
    clearTimeout(timer)
  }
}
