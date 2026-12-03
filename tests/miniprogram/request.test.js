const test = require('node:test')
const assert = require('node:assert/strict')
const { randomBytes } = require('node:crypto')
const { createClient } = require('../../miniprogram/shared/request')

function fixture(env = 'develop', addresses = { develop: 'http://localhost:8080' }) {
  const calls = []
  const storage = new Map()
  const platform = {
    getAccountInfoSync: () => ({ miniProgram: { envVersion: env } }),
    getRandomValues: ({ length, success }) => success({ randomValues: Uint8Array.from(randomBytes(length)).buffer }),
    getStorageSync: key => storage.get(key),
    setStorageSync: (key, value) => storage.set(key, value),
    removeStorageSync: key => storage.delete(key),
    request: options => calls.push(options)
  }
  const client = createClient(platform, addresses)
  client.setSession({ user_id: '21', access_token: 'token' })
  return { client, calls, platform }
}

function reply(call, status, code, data, details = []) {
  call.success({ statusCode: status, data: { code, message: code, data, details, trace_id: 't-' + status } })
}

const path = '/households/7/recipes'
const original = { name: '番茄炒蛋', steps: [{ minutes: 5 }] }

test('按环境选择地址，受保护请求附带令牌，ID 与服务端游标原样返回', async () => {
  const addresses = { develop: 'http://localhost:8080', trial: 'https://trial.example', release: 'https://release.example' }
  for (const env of Object.keys(addresses)) {
    const { client, calls } = fixture(env, addresses)
    const data = { items: [{ id: '9007199254740993' }], next_cursor: 'c1_k9q' }
    const result = client.request({ path, data: { limit: 1 } })
    assert.equal(calls[0].url, addresses[env] + '/api/v1' + path)
    assert.equal(calls[0].header.Authorization, 'Bearer token')
    reply(calls[0], 200, 'OK', data)
    assert.deepEqual((await result).data, data)
    const login = client.request({ method: 'POST', path: '/sessions', auth: false, data: { code: 'wx-code' } })
    assert.equal(calls[1].header.Authorization, undefined)
    reply(calls[1], 201, 'OK', null)
    assert.equal((await login).data, null)
  }
})

test('单一 API_BASE_URL 在三个环境均可使用，请求地址只拼接一次版本前缀', async () => {
  for (const env of ['develop', 'trial', 'release']) {
    const { client, calls } = fixture(env, 'https://api.example/')
    const pending = client.request({ path })
    assert.equal(calls[0].url, 'https://api.example/api/v1' + path)
    reply(calls[0], 200, 'OK', null)
    await pending
  }
})

test('未配置环境、正式版 HTTP 地址均在发送前报错', async () => {
  for (const { client, calls } of [fixture('trial'), fixture('release', { release: 'http://localhost' })]) {
    await assert.rejects(client.request({ path }), { code: 'API_CONFIG_ERROR' })
    assert.equal(calls.length, 0)
  }
})

test('区分业务错误并保留字段定位、冲突版本和请求标识', async () => {
  const { client, calls } = fixture()
  for (const [status, code, details] of [
    [400, 'VALIDATION_ERROR', [{ field: 'steps[0].minutes', issue: '每步时长须为 1–240 分钟' }]],
    [403, 'HOUSEHOLD_FORBIDDEN', []],
    [409, 'REVISION_CONFLICT', [{ field: 'revision', current_revision: 4 }]],
    [409, 'IDEMPOTENCY_CONFLICT', []]
  ]) {
    const pending = client.request({ path })
    reply(calls.pop(), status, code, null, details)
    await assert.rejects(pending, { name: 'RequestError', status, code, details, trace_id: 't-' + status, retryable: false })
  }
  const invalid = client.request({ path })
  calls.pop().success({ statusCode: 502, data: 'Bad Gateway', header: { 'X-Request-ID': 't-proxy' } })
  await assert.rejects(invalid, { code: 'INVALID_RESPONSE', status: 502, trace_id: 't-proxy' })
})

test('迟到的 401 不会清除新会话，当前会话失效后阻止受保护请求', async () => {
  const { client, calls } = fixture()
  const stale = client.request({ path })
  client.setSession({ user_id: '21', access_token: 'renewed' })
  reply(calls.pop(), 401, 'UNAUTHENTICATED', null)
  await assert.rejects(stale, { code: 'UNAUTHENTICATED', trace_id: 't-401' })
  const active = client.request({ path })
  assert.equal(calls[0].header.Authorization, 'Bearer renewed')
  reply(calls.pop(), 401, 'UNAUTHENTICATED', null)
  await assert.rejects(active, { status: 401 })
  await assert.rejects(client.request({ path }), { code: 'UNAUTHENTICATED' })
  assert.equal(calls.length, 0)
})

test('仅查询和声明幂等的提交可在网络故障后重试，普通写请求只发送一次', async () => {
  const { client, calls } = fixture()
  for (const method of ['GET', 'POST', 'PUT', 'DELETE']) {
    const pending = client.request({ path, method })
    assert.equal(calls.length, 1)
    calls.pop().fail({ errMsg: 'request:fail connection closed' })
    await assert.rejects(pending, { code: 'NETWORK_ERROR', retryable: method === 'GET' })
    assert.equal(calls.length, 0)
  }
})

test('重复点击合并，超时后沿用原号与深层参数，新提交使用新号', async () => {
  const { client, calls } = fixture()
  const form = JSON.parse(JSON.stringify(original))
  const action = client.createSubmission({ path, data: form })
  const first = action.send()
  assert.equal(action.send(), first)
  await Promise.resolve()
  assert.equal(calls.length, 1)
  const firstBody = calls[0].data
  assert.match(firstBody.request_id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
  calls[0].fail({ errMsg: 'request:fail timeout' })
  await assert.rejects(first, { code: 'TIMEOUT', retryable: true })
  form.steps[0].minutes = 8
  const retry = action.send()
  assert.deepEqual(calls[1].data, firstBody)
  assert.equal(calls[1].data.steps[0].minutes, 5)
  reply(calls[1], 201, 'OK', { id: '301' })
  assert.equal((await retry).data.id, '301')
  assert.equal(await action.send(), await retry)
  const next = client.createSubmission({ path, data: form }).send()
  await Promise.resolve()
  assert.equal(calls.length, 3)
  assert.notEqual(calls[2].data.request_id, firstBody.request_id)
  assert.equal(calls[2].data.steps[0].minutes, 8)
  reply(calls[2], 201, 'OK', { id: '302' })
  await next
})

test('业务冲突不重发，换账号后不能继续提交原账号参数', async () => {
  const { client, calls } = fixture()
  const action = client.createSubmission({ path, data: original })
  const attempt = action.send()
  await Promise.resolve()
  reply(calls.pop(), 409, 'REVISION_CONFLICT', null)
  await assert.rejects(attempt, { code: 'REVISION_CONFLICT' })
  await assert.rejects(action.send(), { code: 'REVISION_CONFLICT' })
  const other = client.createSubmission({ path, data: original })
  client.setSession({ user_id: '22', access_token: 'other' })
  await assert.rejects(other.send(), { code: 'ACCOUNT_CHANGED' })
  assert.equal(calls.length, 0)
})

test('联调页展示加载、成功、首次超时及登录失效，重试时保留输入', async t => {
  let options
  t.mock.method(globalThis, 'setTimeout', (fn) => setImmediate(fn))
  globalThis.wx = fixture().platform
  globalThis.Page = value => { options = value }
  t.after(() => { delete globalThis.Page; delete globalThis.wx })
  require('../../miniprogram/pages/request-demo/request-demo')
  const page = { ...options, data: { ...options.data }, setData(patch) { Object.assign(this.data, patch) } }
  const loading = page.onLoad()
  assert.equal(page.data.state, 'loading')
  await loading
  assert.equal(page.data.state, 'ready')

  for (const [scenario, name, expected] of [['success', '番茄炒蛋', '301'], ['timeout', '鸡蛋羹', '302'], ['expired', '荷包蛋', '303']]) {
    page.editName({ detail: { value: name } })
    page.changeScenario({ currentTarget: { dataset: { value: scenario } } })
    const pending = page.submit()
    assert.equal(page.data.state, 'sending')
    await pending
    if (scenario === 'timeout') {
      assert.equal(page.data.state, 'retry')
      assert.equal(page.data.name, name)
      await page.submit()
    }
    if (scenario === 'expired') {
      assert.equal(page.data.state, 'expired')
      assert.equal(page.data.name, name)
      page.restoreSession()
      await page.submit()
    }
    assert.equal(page.data.state, 'saved')
    assert.equal(page.data.message, '已保存，菜谱 ID ' + expected)
  }
  await page.loadRecipes()
  assert.equal(page.data.message, '已加载 3 道测试菜谱')
})

test('401 后保留原提交，换账号时拒绝重放', async () => {
  for (const user of ['21', '22']) {
    const { platform, calls } = fixture()
    const client = createClient(platform, 'http://localhost:8080', async () => {
      const next = {user_id: user, access_token: 'new-token'}
      client.setSession(next)
      return next
    })
    const pending = client.request({path, method: 'POST', data: original})
    reply(calls.shift(), 401, 'UNAUTHENTICATED', null)
    if (user === '22') {
      await assert.rejects(pending, {code: 'ACCOUNT_CHANGED'})
      assert.equal(calls.length, 0)
    } else {
      await new Promise(resolve => setImmediate(resolve))
      assert.deepEqual(calls[0].data, original)
      assert.equal(calls[0].header.Authorization, 'Bearer new-token')
      reply(calls.shift(), 201, 'OK', {id: '1'})
      await pending
    }
  }
})
