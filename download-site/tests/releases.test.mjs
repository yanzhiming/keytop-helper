import test from 'node:test'
import assert from 'node:assert/strict'
import onRequest from '../edge-functions/api/releases.js'

const manifest = { schema: 1, version: '1.2.5', files: [{ name: 'keytop-helper-android-arm64.apk', os: 'android', arch: 'arm64', kind: 'apk' }] }
const request = method => new Request('https://kthelper.atour.life/api/releases?url=https://untrusted.example', { method })

test('proxies the fixed public manifest as JSON without caching; ignores caller URL parameters', async t => {
  let upstream
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    upstream = url
    assert.equal(options.redirect, 'follow')
    return Response.json(manifest)
  })
  const response = await onRequest({ request: request('GET') })
  assert.equal(response.status, 200)
  assert.deepEqual(await response.json(), manifest)
  assert.equal(response.headers.get('Cache-Control'), 'no-store')
  assert.equal(response.headers.get('X-Robots-Tag'), 'noindex, nofollow, noarchive, nosnippet')
  assert.match(upstream, /^https:\/\/cnb\.cool\/yanzhiming\/keytop-helper\/-\/releases\/latest\/download\/update\.json\?t=\d+$/)
})

test('HEAD returns headers without a body; other methods never contact upstream', async t => {
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => { calls++; return Response.json(manifest) })
  const head = await onRequest({ request: request('HEAD') })
  assert.equal(head.status, 200)
  assert.equal(await head.text(), '')
  const post = await onRequest({ request: request('POST') })
  assert.equal(post.status, 405)
  assert.equal(post.headers.get('Allow'), 'GET, HEAD')
  assert.equal(calls, 1)
})

test('upstream failures, HTML, invalid schemas and oversized responses fail with generic JSON', async t => {
  for (const response of [new Response('Unavailable', { status: 503 }), new Response('<html>Login</html>'), Response.json({ version: '1.2.5', files: [] }), new Response('x'.repeat(256 * 1024 + 1))]) {
    const mock = t.mock.method(globalThis, 'fetch', async () => response)
    const result = await onRequest({ request: request('GET') })
    assert.equal(result.status, 502)
    assert.equal(result.headers.get('Cache-Control'), 'no-store')
    const error = await result.json()
    assert.equal(error.error, '暂时无法获取最新版本，请稍后重试')
    assert.match(error.code, /^(UPSTREAM_HTTP_503|INVALID_MANIFEST|MANIFEST_TOO_LARGE)$/)
    mock.mock.restore()
  }
})


test('accepts EdgeOne ArrayBuffer and string stream chunks without relying on TextDecoder', async t => {
  const payload = { ...manifest, description: '停车台账助手' }
  const text = JSON.stringify(payload)
  const encoded = new TextEncoder().encode(text)
  for (const chunks of [[encoded.slice(0, 17).buffer, encoded.slice(17).buffer], [text.slice(0, 17), text.slice(17)]]) {
    let index = 0
    const reader = { read: async () => index < chunks.length ? { value: chunks[index++], done: false } : { done: true }, releaseLock() {} }
    const mock = t.mock.method(globalThis, 'fetch', async () => ({ ok: true, status: 200, body: { getReader: () => reader } }))
    const result = await onRequest({ request: request('GET') })
    assert.equal(result.status, 200)
    assert.deepEqual(await result.json(), payload)
    mock.mock.restore()
  }
})
