const test = require('node:test')
const assert = require('node:assert/strict')
const {refreshHousehold, exitHousehold} = require('../shared/household')
const profile = require('../features/profile')
const store = require('../model/store')

test('两页同名称呼按 ID 展示，仅当前账号标为我，并识别家庭创建人', async t => {
  const seen = []
  global.getApp = () => ({api: {
    cacheKey: () => 'test',
    getSession: () => ({user_id: '22'}),
    async request({path, data}) {
      seen.push(path)
      if (path === '/households') return {data: {items: [{id: '7', name: '厨房', owner_id: '21'}], next_cursor: null}}
      if (path === '/households/current') return {data: {id: '7', name: '厨房', owner_id: '21'}}
      return {data: {items: [{user_id: data.cursor ? '22' : '21', display_name: '小林', cooking_bio: '', is_owner: !data.cursor}], next_cursor: data.cursor ? null : 'next'}}
    }
  }})
  t.after(() => {delete global.getApp})
  const page = {data: {}, setData(values) {Object.assign(this.data, values)}}
  await refreshHousehold.call(page)
  assert.deepEqual(page.data.members.map(m => [m.user_id, m.self, m.owner]), [['21', false, true], ['22', true, false]])
  assert.equal(page.data.isOwner, false)
  assert.equal(seen.length, 4)
})

test('家庭页切回时保留成员和统计，整批数据就绪后才替换', async t => {
  let name = '旧厨房'
  const app = {api: {
    getSession: () => ({user_id: '21'}),
    cacheKey: () => 'household-refresh',
    async request({path}) {
      return path === '/households/current' ? {data: {id: '7', name}} : {data: {items: []}}
    }
  }}
  global.getApp = () => app
  t.after(() => { delete global.getApp; store.setScope(store.GUEST_SCOPE) })
  const page = {data: {}, setData(values) { Object.assign(this.data, values) }}
  await refreshHousehold.call(page, () => ({cookCount: 1}))
  name = '新厨房'
  let finishStats, statsStarted
  const pending = new Promise(resolve => { statsStarted = resolve })
  const refresh = refreshHousehold.call(page, () => {
    statsStarted()
    return new Promise(resolve => { finishStats = resolve })
  })
  assert.equal(page.data.ready, true)
  assert.equal(page.data.household.name, '旧厨房')
  await pending
  assert.equal(page.data.household.name, '旧厨房')
  assert.equal(page.data.cookCount, 1)
  finishStats({cookCount: 2})
  await refresh
  assert.equal(page.data.household.name, '新厨房')
  assert.equal(page.data.cookCount, 2)
})

test('我的页链接按创建人/普通成员/个人模式区分解散或退出入口', () => {
  const data = store.get()
  const soloLinks = profile.buildLinks(data, null, false)
  assert.equal(soloLinks.some(item => item.key === 'leaveHousehold' || item.key === 'dissolveHousehold'), false)

  const memberLinks = profile.buildLinks(data, {id: '7', name: '林家'}, false)
  const leaveItem = memberLinks.find(item => item.key === 'leaveHousehold')
  assert.ok(leaveItem)
  assert.equal(leaveItem.label, '退出家庭')
  assert.equal(memberLinks.some(item => item.key === 'dissolveHousehold'), false)

  const ownerLinks = profile.buildLinks(data, {id: '7', name: '林家'}, true)
  const dissolveItem = ownerLinks.find(item => item.key === 'dissolveHousehold')
  assert.ok(dissolveItem)
  assert.equal(dissolveItem.label, '解散家庭')
  assert.equal(ownerLinks.some(item => item.key === 'leaveHousehold'), false)
})

test('普通成员退出与创建人解散分别调用对应接口并清理本地家庭缓存', async t => {
  const deletedPaths = []
  const removedKeys = []
  const toasts = []
  const modals = []
  let confirmNextModal = true
  let currentHousehold = {id: '7', name: '林家的小灶', owner_id: '21'}
  let currentUserId = '22'

  global.wx = {
    removeStorageSync: k => removedKeys.push(k),
    showToast: ({title}) => toasts.push(title),
    showModal({title, content, confirmText, success}) {
      modals.push({title, content, confirmText})
      success({confirm: confirmNextModal})
    }
  }
  const app = {
    account: null,
    api: {
      cacheKey: () => 'test.user.' + currentUserId,
      getSession: () => ({user_id: currentUserId, access_token: 'T'.repeat(43)}),
      async request({path, method = 'GET'}) {
        if (method === 'DELETE') {
          deletedPaths.push(path)
          currentHousehold = null
          return {data: null}
        }
        if (path === '/households/current') return {data: currentHousehold}
        if (path === '/households') return {data: {items: currentHousehold ? [currentHousehold] : [], next_cursor: null}}
        return {data: {items: [], next_cursor: null}}
      }
    },
    async syncHousehold() {
      const proxy = {data: {}, setData() {}}
      await refreshHousehold.call(proxy)
    }
  }
  global.getApp = () => app
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  // 1. 取消确认弹窗时不发起请求
  const memberPage = {
    data: {household: currentHousehold, isOwner: false, members: []},
    setData(patch) { Object.assign(this.data, patch) },
    async refresh() { await refreshHousehold.call(this) }
  }
  confirmNextModal = false
  exitHousehold.call(memberPage)
  assert.equal(modals.pop().confirmText, '退出家庭')
  assert.equal(deletedPaths.length, 0)

  // 2. 普通成员确认退出家庭
  confirmNextModal = true
  exitHousehold.call(memberPage)
  await new Promise(resolve => setTimeout(resolve, 20))
  assert.deepEqual(deletedPaths, ['/households/7/members/current'])
  assert.deepEqual(removedKeys, ['test.user.22.household.7'])
  assert.equal(memberPage.data.household, null)
  assert.equal(toasts.pop(), '已退出家庭')

  // 3. 创建人确认解散家庭
  currentUserId = '21'
  currentHousehold = {id: '9', name: '新厨房', owner_id: '21'}
  const ownerPage = {
    data: {household: currentHousehold, isOwner: true, members: []},
    setData(patch) { Object.assign(this.data, patch) },
    async refresh() { await refreshHousehold.call(this) }
  }
  exitHousehold.call(ownerPage)
  await new Promise(resolve => setTimeout(resolve, 20))
  assert.equal(modals.pop().confirmText, '解散家庭')
  assert.equal(deletedPaths.pop(), '/households/9')
  assert.equal(removedKeys.pop(), 'test.user.21.household.9')
  assert.equal(ownerPage.data.household, null)
  assert.equal(toasts.pop(), '已解散家庭')
})
