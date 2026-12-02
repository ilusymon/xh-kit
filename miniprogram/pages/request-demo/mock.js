const { createClient } = require('../../shared/request')

// 只替换微信传输和缓存。测试令牌、录菜结果均留在页面实例内。
function createDemo(platform, getScenario) {
  let session
  let trace = 0
  const recipes = new Map()
  const client = createClient({
    getAccountInfoSync: () => platform.getAccountInfoSync(),
    getRandomValues: options => platform.getRandomValues(options),
    getStorageSync: () => session,
    setStorageSync: (_, value) => { session = value },
    removeStorageSync: () => { session = null },
    request({ method, data, success, fail }) {
      setTimeout(() => {
        const trace_id = 'demo-' + (++trace)
        const reply = (statusCode, code, message, result) => success({
          statusCode, data: { code, message, data: result, details: [], trace_id }
        })
        if (method === 'GET') {
          return reply(200, 'OK', '成功', { items: Array.from(recipes.values()), next_cursor: null })
        }
        if (getScenario() === 'expired') return reply(401, 'UNAUTHENTICATED', '请重新登录', null)
        const id = data.request_id
        if (!recipes.has(id)) {
          recipes.set(id, { id: String(301 + recipes.size), name: data.name })
          // 模拟服务端已保存、响应途中丢失。相同请求号重试应取回首次创建的菜谱。
          if (getScenario() === 'timeout') return fail({ errMsg: 'request:fail timeout' })
        }
        reply(201, 'OK', '已保存', { id: recipes.get(id).id, household_id: '7', revision: 1 })
      }, 350)
    }
  }, 'https://mock.invalid')
  function login() {
    client.setSession({ user_id: '21', access_token: 'demo-session' })
  }
  login()
  return { client, login }
}

module.exports = { createDemo }
