class RequestError extends Error {
  constructor(code, message, { status = 0, trace_id = '', details = [], retryable = false } = {}) {
    super(message)
    this.name = 'RequestError'
    Object.assign(this, { code, status, trace_id, details, retryable })
  }
}

function uuid(platform) {
  return new Promise((resolve, reject) => {
    const fail = () => reject(new RequestError('REQUEST_ID_ERROR', '无法生成请求号，请重试', { retryable: true }))
    if (!platform.getRandomValues) return fail()
    platform.getRandomValues({
      length: 16,
      fail,
      success({ randomValues }) {
        // UUID v4 的版本位和变体位固定，其余位保留微信提供的随机值。
        const bytes = new Uint8Array(randomValues)
        bytes[6] = (bytes[6] & 0x0f) | 0x40
        bytes[8] = (bytes[8] & 0x3f) | 0x80
        const hex = Array.from(bytes, byte => ('0' + byte.toString(16)).slice(-2)).join('')
        resolve([hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-'))
      }
    })
  })
}

function unpack({ statusCode: status, data: body, header = {} }) {
  const traceHeader = Object.keys(header).find(key => key.toLowerCase() === 'x-request-id')
  const trace_id = (body && body.trace_id) || header[traceHeader] || ''
  if (body && typeof body.code === 'string' && typeof body.message === 'string') {
    if ((status === 200 || status === 201) && body.code === 'OK' &&
        Object.prototype.hasOwnProperty.call(body, 'data')) {
      return { code: body.code, message: body.message, data: body.data, trace_id }
    }
    if (body.code !== 'OK') {
      throw new RequestError(body.code, body.message, {
        status, trace_id, details: Array.isArray(body.details) ? body.details : []
      })
    }
  }
  throw new RequestError('INVALID_RESPONSE', '服务响应异常，请稍后再试', { status, trace_id })
}

function createClient(platform, baseUrl, renew) {
  const env = platform.getAccountInfoSync().miniProgram.envVersion
  // 一个地址供各版本共用，也可在本地配置中按微信环境分别指定地址。
  const origin = typeof baseUrl === 'string' ? baseUrl : baseUrl && baseUrl[env]
  const sessionKey = 'xh.api.session.' + env + '.' + origin
  const getSession = () => platform.getStorageSync(sessionKey) || null

  let lastOwner = getSession()?.user_id

  async function dispatch({ path, method = 'GET', data, auth = true }, safeWrite = false, owner) {
    if (!origin || (env !== 'develop' && !/^https:\/\//.test(origin))) {
      throw new RequestError('API_CONFIG_ERROR', '请配置当前小程序环境的 API 地址')
    }
    if (typeof path !== 'string' || !/^\/(?!\/)/.test(path)) {
      throw new RequestError('INVALID_PATH', '请使用相对于 /api/v1 的业务路径')
    }
    const session = auth ? getSession() : null
    const header = { 'content-type': 'application/json' }
    if (auth) {
      if (!session || !session.access_token) throw new RequestError('UNAUTHENTICATED', '请重新登录')
      if (owner !== undefined && owner !== session.user_id) {
        throw new RequestError('ACCOUNT_CHANGED', '账号已切换，请重新填写')
      }
      header.Authorization = 'Bearer ' + session.access_token
    }

    const response = await new Promise((resolve, reject) => platform.request({
      url: origin.replace(/\/$/, '') + '/api/v1' + path,
      method, data, header, timeout: 10000,
      success: resolve,
      fail(error) {
        const timeout = /timeout|timed out/i.test(error.errMsg || '')
        reject(new RequestError(timeout ? 'TIMEOUT' : 'NETWORK_ERROR',
          timeout ? '请求超时，请检查网络' : '网络连接失败', { retryable: method === 'GET' || safeWrite }))
      }
    }))
    // 并发请求可能在重新登录后才返回 401，只清除发起该请求时使用的旧会话。
    if (auth && response.statusCode === 401) {
      const current = getSession()
      if (current && current.access_token === session.access_token) platform.removeStorageSync(sessionKey)
    }
    return unpack(response)
  }

  async function request(options, safeWrite, owner) {
    const start = getSession()
    const expected = owner || (start && start.user_id) || lastOwner
    let result
    try {
      result = await dispatch(options, safeWrite, owner)
    } catch (error) {
      if (!renew || options.auth === false || error.code !== 'UNAUTHENTICATED') throw error
      const current = getSession() || await renew()
      if (expected && expected !== current.user_id) throw new RequestError('ACCOUNT_CHANGED', '账号已切换，请重新填写')
      result = await dispatch(options, safeWrite, current.user_id)
    }
    if (options.auth !== false && expected && getSession()?.user_id !== expected) {
      throw new RequestError('ACCOUNT_CHANGED', '账号已切换，请重新填写')
    }
    return result
  }

  // 仅用于契约明确按 request_id 去重的写接口。一个对象代表用户的一次提交。
  function createSubmission({ path, method = 'POST', data }) {
    const session = getSession()
    if (!session || !session.user_id) throw new RequestError('UNAUTHENTICATED', '请重新登录')
    const owner = session.user_id
    const snapshot = JSON.stringify(data || {})
    let requestId
    let attempt
    return {
      send() {
        if (!attempt) {
          attempt = (async () => {
            if (!requestId) requestId = await uuid(platform)
            const body = Object.assign(JSON.parse(snapshot), { request_id: requestId })
            return request({ path, method, data: body }, true, owner)
          })().catch(error => {
            // 保留原号、路径和参数；仅网络故障或原账号恢复登录后允许再次发送。
            if (error.retryable || error.code === 'UNAUTHENTICATED') attempt = null
            throw error
          })
        }
        // 双击共用在途请求；成功后继续返回首次结果。
        return attempt
      }
    }
  }

  return {
    request,
    cacheKey: () => sessionKey + '.user.' + (getSession()?.user_id || 'guest'),
    createSubmission,
    getSession,
    setSession(session) {
      lastOwner = session.user_id
      platform.setStorageSync(sessionKey, session)
    },
    clearSession: () => platform.removeStorageSync(sessionKey)
  }
}

module.exports = { createClient, RequestError }
