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
    assert.deepEqual(await result.json(), { error: '暂时无法获取最新版本，请稍后重试' })
    mock.mock.restore()
  }
})
