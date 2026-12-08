const test = require('node:test')
const assert = require('node:assert/strict')
const store = require('../model/store')
const pageFactory = require('../shared/page')
const { refreshHousehold } = require('../shared/household')
const kitchen = require('../features/kitchen')
const social = require('../features/social')
const profile = require('../features/profile')

function createPageInstance(name, feature, initialQuery = {}) {
  const def = pageFactory(name, feature)
  const instance = Object.assign({}, def, {
    data: JSON.parse(JSON.stringify(def.data)),
    query: initialQuery,
    setData(patch, cb) {
      Object.assign(this.data, patch)
      if (cb) cb()
    }
  })
  return instance
}

test('首次等待会话和业务响应，切回时保留内容，失败后可重试', async t => {
  let sessionReady
  let resolveSync, rejectSync
  let requests = 0
  const messages = []
  const ready = new Promise(resolve => { sessionReady = resolve })
  global.getApp = () => ({ready, api: {getSession: () => ({user_id: '21'})}})
  global.wx = {
    getWindowInfo: () => ({windowWidth: 375}),
    getMenuButtonBoundingClientRect: () => null,
    showToast: ({title}) => messages.push(title)
  }
  t.after(() => { delete global.getApp; delete global.wx })
  const page = createPageInstance('recipe', {
    async sync() {
      requests++
      this.dish = await new Promise((resolve, reject) => { resolveSync = resolve; rejectSync = reject })
    },
    read() { return {r: this.dish} }
  })
  page.onLoad({id: '1'})
  const first = page.onShow()
  assert.equal(page.data.pageLoading, true)
  assert.equal(requests, 0)
  sessionReady()
  await Promise.resolve()
  await page.onShow()
  assert.equal(requests, 1)
  assert.equal(page.data.pageLoading, true)
  rejectSync(new Error('连接超时'))
  await first
  assert.equal(page.data.pageError, '连接超时')
  assert.equal(page.data.pageLoading, false)

  const retry = page.loadPage()
  assert.equal(page.data.pageLoading, true)
  resolveSync('第一版')
  await retry
  assert.equal(page.data.pageError, '')
  assert.equal(page.data.r, '第一版')
  const background = page.onShow()
  assert.equal(page.data.pageLoading, false)
  assert.equal(page.data.r, '第一版')
  rejectSync(new Error('刷新超时'))
  await background
  assert.equal(page.data.r, '第一版')
  assert.equal(page.data.pageError, '')
  assert.deepEqual(messages, ['刷新超时'])
  const next = page.onShow()
  resolveSync('第二版')
  await next
  assert.equal(page.data.r, '第二版')
})

test('未登录访客态保持空私有数据，保留发现公开内容且不发家庭请求', async t => {
  const calls = []
  global.getApp = () => ({
    ready: Promise.resolve(),
    account: { loggedIn: false, ready: true, household: null, members: [], me: '' },
    api: {
      cacheKey: () => 'guest',
      getSession: () => null,
      clearSession: () => {},
      async request(req) {
        calls.push(req.path)
        throw new Error('should not request while logged out')
      }
    }
  })
  t.after(() => {
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope(store.GUEST_SCOPE)
  const guestData = store.get()
  assert.equal(guestData.recipes.length, 0)
  assert.equal(guestData.arrangements.length, 0)
  assert.equal(guestData.cookCount, 0)
  assert.equal(guestData.following.length, 0)
  assert.equal(guestData.pantry.length, 0)
  assert.ok(guestData.posts.length > 0)
  assert.equal(guestData.posts.some(p => p.liked || p.collected || p.savedAs), false)

  const mePage = { data: {}, setData(v) { Object.assign(this.data, v) } }
  await refreshHousehold.call(mePage)
  assert.equal(calls.length, 0)
  assert.equal(mePage.data.loggedIn, false)
  assert.equal(mePage.data.ready, true)
  assert.equal(mePage.data.error, '')
})

test('未登录写操作与受保护路由弹出登录卡，公开浏览放行，登录后恢复原操作', async t => {
  let session = null
  const navigated = []
  const toasts = []
  const storage = new Map()

  global.wx = {
    getStorageSync: k => storage.get(k),
    setStorageSync: (k, v) => storage.set(k, v),
    removeStorageSync: k => storage.delete(k),
    showToast: ({ title }) => toasts.push(title),
    switchTab: ({ url }) => navigated.push(['tab', url]),
    navigateTo: ({ url }) => navigated.push(['nav', url]),
    redirectTo: ({ url }) => navigated.push(['redirect', url])
  }
  global.getApp = () => ({
    ready: Promise.resolve(),
    account: { loggedIn: !!session, ready: true, household: null, members: [], me: '' },
    api: {
      cacheKey: () => 'test.user.' + (session ? session.user_id : 'guest'),
      getSession: () => session
    },
    async login() {
      session = { user_id: '31', access_token: 'T'.repeat(43) }
      store.setScope('test.user.31.household.none')
      return session
    }
  })
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope(store.GUEST_SCOPE)
  const home = createPageInstance('index', kitchen.index)
  home.refresh()
  assert.equal(home.data.loggedIn, false)
  assert.equal(home.data.family, '星禾小灶')

  // 公开浏览放行
  home.go({ currentTarget: { dataset: { page: 'discover' } } })
  assert.equal(home.data.sheet, '')
  assert.deepEqual(navigated.pop(), ['tab', '/pages/discover/discover'])

  // 受保护页面拦截并弹登录半屏
  home.go({ currentTarget: { dataset: { page: 'edit' } } })
  assert.equal(home.data.sheet, 'login')
  assert.equal(navigated.length, 0)

  // 完成一键登录后自动关闭半屏并继续跳往原目标页
  await home.confirmLogin()
  assert.equal(home.data.sheet, '')
  assert.equal(home.data.loggedIn, true)
  assert.equal(home.data.family, '我的小灶')
  assert.deepEqual(navigated.pop(), ['nav', '/pages/edit/edit'])
  assert.ok(toasts.includes('登录成功'))
})

test('新账号空状态文案、个人/家庭模式链接及演示数据加载与清空闭环', async t => {
  const storage = new Map()
  const toasts = []
  global.wx = {
    getStorageSync: k => storage.get(k),
    setStorageSync: (k, v) => storage.set(k, v),
    showToast: ({ title }) => toasts.push(title)
  }
  global.getApp = () => ({
    ready: Promise.resolve(),
    account: { loggedIn: true, ready: true, household: null, members: [], me: '' },
    api: {
      cacheKey: () => 'test.user.55',
      getSession: () => ({ user_id: '55', access_token: 'A'.repeat(43) })
    }
  })
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope('test.user.55.household.none')
  store.reset()

  // 1. 新账号默认空状态
  const data = store.get()
  assert.equal(store.hasUserData(data), false)
  assert.equal(data.recipes.length, 0)
  assert.equal(data.arrangements.length, 0)

  const home = createPageInstance('index', kitchen.index)
  home.refresh()
  assert.equal(home.data.family, '我的小灶')
  assert.equal(home.data.hasArrangements, false)
  assert.equal(home.data.quick.length, 0)
  assert.equal(home.data.old.length, 0)

  // 空菜谱下（含未加入家庭的个人模式）点「随便来三道」直接给出明确录菜提示，不强制建家
  await home.random()
  assert.equal(home.data.sheet, '')
  assert.equal(toasts.pop(), '家里还没有菜谱，先去录一道或去「发现」看看')

  // 菜谱页与选菜抽屉空文案
  const catalog = createPageInstance('recipes', kitchen.recipes)
  catalog.refresh()
  assert.equal(catalog.data.count, 0)
  assert.equal(catalog.data.sections.length, 0)
  assert.equal(pageFactory.pickEmptyMessage(false, ''), '家里还没有菜谱，先去录一道吧')
  assert.equal(pageFactory.pickEmptyMessage(true, '龙虾'), '没找到匹配的菜')
  assert.equal(pageFactory.pickEmptyMessage(true, ''), '家里的菜都选上了')

  // 发现页「关注」空状态区分未登录、无关注、无匹配
  assert.equal(social.discoverEmpty('关注', false, false).emptyAction, 'login')
  assert.equal(social.discoverEmpty('关注', true, false).emptyAction, 'recommend')
  assert.equal(social.discoverEmpty('关注', true, true).emptyTitle, '关注的人还没发这类笔记')

  // 我的页：个人模式无「邀请家人」，空数据时显示「加载演示数据」
  const soloLinks = profile.buildLinks(data, null)
  assert.equal(soloLinks.some(item => item.key === 'invite'), false)
  assert.equal(soloLinks.some(item => item.key === 'loadDemo'), true)
  assert.equal(soloLinks.some(item => item.key === 'logout'), true)

  // 邀请码提取支持纯 token 与完整分享路径
  const token = 'Z'.repeat(43)
  assert.equal(profile.extractToken(token), token)
  assert.equal(profile.extractToken('/pages/invite/invite?token=' + token), token)

  // 2. 加载演示数据后切换为「重置演示数据」，家庭模式下包含「邀请家人」
  store.loadDemo()
  assert.equal(store.hasUserData(), true)
  assert.ok(store.get().recipes.length > 0)
  const familyLinks = profile.buildLinks(store.get(), { id: '7', name: '林家的小灶' })
  assert.equal(familyLinks.some(item => item.key === 'invite'), true)
  assert.equal(familyLinks.some(item => item.key === 'reset'), true)

  // 3. 清空后回到无数据状态
  store.reset()
  assert.equal(store.hasUserData(), false)
  assert.equal(store.get().recipes.length, 0)
})
