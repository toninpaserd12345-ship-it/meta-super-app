import assert from 'node:assert/strict'

const tenants = [
  { account: { id: 'synthetic-a', name: 'Workspace A', slug: 'a' }, role: 'owner', claims: ['*'] },
  { account: { id: 'synthetic-b', name: 'Workspace B', slug: 'b' }, role: 'viewer', claims: ['pages:read'] },
]
const user = { id: 'synthetic-user', name: 'Test User', email: 'v2@example.test', accounts: tenants }
const token = 'synthetic-session'
const results = []
const originalFetch = globalThis.fetch
globalThis.fetch = async (input, init) => {
  const url = new URL(input instanceof Request ? input.url : input)
  assert.equal(url.origin, 'http://127.0.0.1:8080', 'Smoke tests may only use the synthetic upstream')
  const headers = new Headers(init?.headers)
  if (url.pathname === '/auth/login') return Response.json({ token, user })
  if (url.pathname === '/auth/me') return headers.get('Authorization') === 'Bearer ' + token ?
    Response.json(user) : Response.json({}, { status: 401 })
  assert.equal(url.pathname, '/api/v1/products')
  const account = tenants.find(item => item.account.id === headers.get('X-Account-ID'))
  assert.ok(account)
  results.push(account.account.id)
  return init?.method === 'POST' && !account.claims.includes('*') ?
    Response.json({ error: 'Read-only workspace' }, { status: 403 }) :
    Response.json({ items: [{ id: account.account.id + '-product' }] })
}
const { handler } = await import('../.output/server/index.mjs')
async function request(path, { method = 'GET', cookie = '', body } = {}) {
  return handler({
    path, httpMethod: method,
    headers: { host: 'preview.example.test', cookie, 'content-type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    requestContext: { identity: { sourceIp: '127.0.0.1' } },
  })
}
try {
  const login = await request('/api/auth/login', {
    method: 'POST', body: { email: user.email, password: 'synthetic-password' },
  })
  assert.equal(login.statusCode, 200)
  assert.equal(JSON.parse(login.body).activeAccount.id, 'synthetic-a')
  const cookie = 'app_session=' + token
  assert.equal((await request('/api/auth/me')).statusCode, 401)
  const allowed = await request('/api/auth/account', { method: 'POST', cookie, body: { accountId: 'synthetic-b' } })
  assert.equal(allowed.statusCode, 200)
  assert.equal(JSON.parse(allowed.body).activeAccount.id, 'synthetic-b')
  const denied = await request('/api/auth/account', { method: 'POST', cookie, body: { accountId: 'outside' } })
  assert.equal(denied.statusCode, 403)
  const path = '/api/proxy/api/v1/products'
  for (const id of ['synthetic-a', 'synthetic-b', 'outside']) {
    const response = await request(path, { cookie: cookie + '; active_account=' + id })
    assert.equal(response.statusCode, 200)
    assert.equal(JSON.parse(response.body).items[0].id, (id === 'outside' ? 'synthetic-a' : id) + '-product')
  }
  const write = await request(path, { method: 'POST', cookie: cookie + '; active_account=synthetic-b', body: {} })
  assert.equal(write.statusCode, 403)
  assert.deepEqual(results, ['synthetic-a', 'synthetic-b', 'synthetic-a', 'synthetic-b'])
  console.log('PASS: built Nitro login, session, workspace switching, tenant header and upstream permission error')
} finally {
  globalThis.fetch = originalFetch
}
