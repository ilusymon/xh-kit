const test = require('node:test')
const assert = require('node:assert/strict')
const store = require('../model/store')
const pageFactory = require('../shared/page')
const kitchenApi = require('../shared/kitchen-api')
const { createClient } = require('../shared/request')
const kitchen = require('../features/kitchen')
const editor = require('../features/editor')
const meals = require('../features/meals')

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
  if (feature.start) feature.start.call(instance, initialQuery)
  return instance
}

function deterministicRandomValues(counterRef) {
  return ({ length, success }) => {
    const n = ++counterRef.value
    const bytes = new Uint8Array(length)
    bytes[0] = n & 0xff
    bytes[1] = (n >> 8) & 0xff
    success({ randomValues: bytes.buffer })
  }
}

test('上海时区日期换算在跨 UTC 日界线时保持准确', () => {
  assert.equal(kitchenApi.shanghaiDate('2026-12-01T16:30:00Z'), '2026-12-02')
  assert.equal(kitchenApi.shanghaiDate('2026-12-01T15:59:59Z'), '2026-12-01')
  assert.equal(kitchenApi.shanghaiDate('2026-12-05'), '2026-12-05')
})

test('个人模式（不加入家庭）自动绑定服务端个人小灶，正常完成录菜、点菜与餐次安排', async t => {
  const navigated = []
  const toasts = []
  const sessionStore = new Map()
  const localStore = new Map()
  const rng = { value: 100 }
  const seenPaths = []

  const personalRecipes = []
  let personalDraft = {
    id: '801',
    household_id: '12',
    status: 'draft',
    meal_type: 'dinner',
    service_date: null,
    diners: 4,
    revision: 1,
    dishes: []
  }
  const personalMeals = []

  const api = createClient({
    getAccountInfoSync: () => ({ miniProgram: { envVersion: 'develop' } }),
    getRandomValues: deterministicRandomValues(rng),
    getStorageSync: k => sessionStore.get(k),
    setStorageSync: (k, v) => sessionStore.set(k, v),
    removeStorageSync: k => sessionStore.delete(k),
    request({ url, method, data, success }) {
      const [rawPath] = url.replace('https://api.test/api/v1', '').split('?')
      seenPaths.push(method + ' ' + rawPath)
      const reply = (statusCode, code, message, payload) =>
        success({ statusCode, data: { code, message, data: payload, details: [], trace_id: 'tr-solo-' + seenPaths.length } })

      if (method === 'GET' && rawPath === '/personal/kitchen') {
        return reply(200, 'OK', '成功', {
          id: '12',
          name: '我的小灶',
          owner_id: '31',
          is_personal: true,
          display_name: '我',
          pantry: ['盐', '生抽']
        })
      }
      if (method === 'POST' && rawPath === '/households/12/recipes') {
        const rec = {
          id: '901',
          household_id: '12',
          name: data.name,
          category: data.category,
          difficulty: data.difficulty,
          base_servings: data.base_servings,
          cover_key: data.cover_key,
          cooking_note: data.cooking_note,
          created_by: '31',
          specialty_user_id: '31',
          specialty_name: '我',
          revision: 1,
          total_minutes: 15,
          times_cooked: 0,
          last_cooked_at: null,
          favorited: false,
          ingredients: [{ name: '长茄子', quantity: 2, amount: '2', unit: '根' }],
          steps: [{ step_no: 1, instruction: '少油煎软', heat: '中火', minutes: 15, tip: '' }]
        }
        personalRecipes.push(rec)
        return reply(201, 'OK', '已保存', { id: '901', household_id: '12', revision: 1 })
      }
      if (method === 'GET' && rawPath === '/households/12/recipes/901') {
        return reply(200, 'OK', '成功', personalRecipes[0])
      }
      if (method === 'GET' && rawPath === '/households/12/recipes') {
        return reply(200, 'OK', '成功', { items: personalRecipes, next_cursor: null })
      }
      if (method === 'GET' && rawPath === '/households/12/draft') {
        return reply(200, 'OK', '成功', personalDraft)
      }
      if (method === 'PUT' && rawPath === '/households/12/draft/dishes/901') {
        personalDraft.dishes = [{
          recipe_id: '901',
          added_by: '31',
          added_by_name: '我',
          position: 1,
          recipe: personalRecipes[0]
        }]
        personalDraft.revision += 1
        return reply(200, 'OK', '成功', personalDraft)
      }
      if (method === 'POST' && rawPath === '/households/12/meals') {
        const created = {
          id: '850',
          household_id: '12',
          service_date: data.service_date,
          meal_type: data.meal_type,
          status: 'pending',
          diners: 4,
          revision: 1,
          dish_count: 1,
          total_minutes: 15,
          created_at: '2026-12-04T08:00:00Z',
          dishes: personalDraft.dishes.slice()
        }
        personalMeals.push(created)
        personalDraft = Object.assign({}, personalDraft, { revision: personalDraft.revision + 1, dishes: [] })
        return reply(201, 'OK', '已安排', created)
      }
      if (method === 'GET' && rawPath === '/households/12/meals') {
        return reply(200, 'OK', '成功', { items: personalMeals, next_cursor: null })
      }
      return reply(200, 'OK', '成功', null)
    }
  }, 'https://api.test')
  api.setSession({ user_id: '31', access_token: 'P'.repeat(43) })

  const appState = {
    ready: Promise.resolve(),
    account: { loggedIn: true, ready: true, household: null, personalKitchen: null, members: [], me: '' },
    api
  }
  global.wx = {
    getStorageSync: k => localStore.get(k),
    setStorageSync: (k, v) => localStore.set(k, v),
    showToast: ({ title }) => toasts.push(title),
    navigateTo: ({ url }) => navigated.push(['nav', url]),
    redirectTo: ({ url }) => navigated.push(['redirect', url]),
    switchTab: ({ url }) => navigated.push(['tab', url])
  }
  global.getApp = () => appState
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope(api.cacheKey() + '.household.none')
  store.reset()

  // 1. 不加入家庭直接打开「安排列表」「确认」等页面不弹拦截半屏
  const home = createPageInstance('index', kitchen.index)
  await home.syncRemote()
  assert.equal(home.data.sheet, '')
  assert.equal(home.data.family, '我的小灶')
  home.go({ currentTarget: { dataset: { page: 'schedule' } } })
  assert.equal(home.data.sheet, '')
  assert.deepEqual(navigated.pop(), ['nav', '/pages/schedule/schedule'])

  // 2. 在个人模式下录菜，自动创建并复用服务端个人小灶 (id=12)
  const editPage = createPageInstance('edit', editor.edit)
  editPage.sample()
  await editPage.saveRecipe()
  assert.equal(editPage.data.sheet, '')
  assert.deepEqual(navigated.pop(), ['redirect', '/pages/recipe/recipe?id=901'])

  // 3. 在个人模式下点菜并确认安排，无需建家即可生成待做餐次
  await home.syncRemote()
  await home.toggleDish({ currentTarget: { dataset: { id: '901' } } })
  assert.equal(home.data.rows.length, 1)

  const confirmPage = createPageInstance('confirm', meals.confirm)
  await confirmPage.syncRemote()
  await confirmPage.submit()
  assert.deepEqual(navigated.pop(), ['redirect', '/pages/success/success?id=850'])

  const schedulePage = createPageInstance('schedule', meals.schedule)
  await schedulePage.syncRemote()
  assert.equal(schedulePage.data.groups.length, 1)
  assert.equal(schedulePage.data.groups[0].meals[0].id, '850')

  // /personal/kitchen 在同一账号会话内只请求一次并被缓存复用
  assert.equal(seenPaths.filter(p => p === 'GET /personal/kitchen').length, 1)
})

test('家庭菜谱闭环：请求号幂等录菜、人份换算、无权限拦截、版本冲突重读与目标态收藏', async t => {
  const toasts = []
  const modals = []
  const navigated = []
  const sessionStore = new Map()
  const localStore = new Map()
  const rng = { value: 0 }
  const seenRequests = []
  let failNextPostOnce = true
  let serverRevision = 1
  let serverRecipe = null

  const api = createClient({
    getAccountInfoSync: () => ({ miniProgram: { envVersion: 'develop' } }),
    getRandomValues: deterministicRandomValues(rng),
    getStorageSync: k => sessionStore.get(k),
    setStorageSync: (k, v) => sessionStore.set(k, v),
    removeStorageSync: k => sessionStore.delete(k),
    request({ url, method, data, success, fail }) {
      const path = url.replace('https://api.test/api/v1', '')
      seenRequests.push({ method, path, data })
      const reply = (statusCode, code, message, payload, details = []) =>
        success({ statusCode, data: { code, message, data: payload, details, trace_id: 'tr-' + seenRequests.length } })

      if (method === 'POST' && path === '/households/7/recipes') {
        if (failNextPostOnce) {
          failNextPostOnce = false
          return fail({ errMsg: 'request:fail timeout' })
        }
        serverRecipe = {
          id: '301',
          household_id: '7',
          name: data.name,
          category: data.category,
          difficulty: data.difficulty,
          base_servings: data.base_servings,
          cover_key: data.cover_key,
          cooking_note: data.cooking_note,
          created_by: '21',
          specialty_user_id: data.specialty_user_id,
          specialty_name: '外婆',
          revision: 1,
          total_minutes: 15,
          times_cooked: 0,
          last_cooked_at: null,
          favorited: false,
          ingredients: [
            { name: '长茄子', quantity: 150, amount: '150', unit: '克' },
            { name: '盐', quantity_text: '适量', amount: '适量', unit: '' }
          ],
          steps: data.steps.map((s, idx) => ({
            step_no: idx + 1,
            instruction: s.instruction,
            heat: s.heat,
            minutes: s.minutes,
            tip: s.tip
          }))
        }
        return reply(201, 'OK', '已保存', { id: '301', household_id: '7', revision: 1 })
      }
      if (method === 'GET' && path.startsWith('/households/7/recipes/301')) {
        return reply(200, 'OK', '成功', serverRecipe)
      }
      if (method === 'GET' && path.startsWith('/households/7/recipes/999')) {
        return reply(404, 'RESOURCE_NOT_FOUND', '资源不存在', null)
      }
      if (method === 'GET' && path.startsWith('/households/7/draft')) {
        return reply(200, 'OK', '成功', { id: '501', household_id: '7', status: 'draft', meal_type: 'dinner', revision: 1, dishes: [] })
      }
      if (method === 'PUT' && path === '/households/7/recipes/301/favorite') {
        serverRecipe = Object.assign({}, serverRecipe, { favorited: data.favorited })
        return reply(200, 'OK', '成功', { recipe_id: '301', favorited: data.favorited })
      }
      if (method === 'PUT' && path === '/households/7/recipes/301') {
        if (data.revision !== serverRevision) {
          return reply(409, 'REVISION_CONFLICT', '内容已被修改，请刷新后重试', null, [
            { field: 'revision', current_revision: serverRevision }
          ])
        }
        serverRevision += 1
        serverRecipe = Object.assign({}, serverRecipe, {
          name: data.name,
          cooking_note: data.cooking_note,
          revision: serverRevision
        })
        return reply(200, 'OK', '已保存', serverRecipe)
      }
      return reply(200, 'OK', '成功', { items: serverRecipe ? [serverRecipe] : [], next_cursor: null })
    }
  }, 'https://api.test')
  api.setSession({ user_id: '21', access_token: 'T'.repeat(43) })

  global.wx = {
    getStorageSync: k => localStore.get(k),
    setStorageSync: (k, v) => localStore.set(k, v),
    showToast: ({ title }) => toasts.push(title),
    showModal({ title, content, confirmText, success }) {
      modals.push({ title, content, confirmText })
      success({ confirm: false })
    },
    navigateTo: ({ url }) => navigated.push(['nav', url]),
    redirectTo: ({ url }) => navigated.push(['redirect', url]),
    switchTab: ({ url }) => navigated.push(['tab', url])
  }
  global.getApp = () => ({
    ready: Promise.resolve(),
    account: {
      loggedIn: true,
      ready: true,
      household: { id: '7', name: '林家小灶', owner_id: '21' },
      members: [
        { user_id: '21', display_name: '小雨', self: true },
        { user_id: '22', display_name: '外婆', self: false }
      ],
      me: '小雨'
    },
    api
  })
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope(api.cacheKey() + '.household.7')
  store.reset()

  // 1. 首次录菜超时失败后重试复用同一 request_id
  const editCreate = createPageInstance('edit', editor.edit)
  editCreate.sample()
  await editCreate.saveRecipe()
  assert.equal(toasts.pop(), '请求超时，请检查网络')
  await editCreate.saveRecipe()
  const postCalls = seenRequests.filter(r => r.method === 'POST' && r.path === '/households/7/recipes')
  assert.equal(postCalls.length, 2)
  assert.equal(postCalls[0].data.request_id, postCalls[1].data.request_id)
  assert.deepEqual(navigated.pop(), ['redirect', '/pages/recipe/recipe?id=301'])

  // 2. 详情页 3 人份 150 克换算到 6 人份显示 300 克，「适量」不变，原方仍为 3 人份
  const detail = createPageInstance('recipe', kitchen.recipe, { id: '301' })
  await detail.syncRemote()
  assert.equal(detail.data.r.base, 3)
  detail.setData({ people: 6 })
  detail.refresh()
  assert.deepEqual(detail.data.r.materials, [
    { name: '长茄子', amount: '300', unit: '克' },
    { name: '盐', amount: '适量', unit: '' }
  ])
  assert.equal(store.byId('301').base, 3)

  // 3. 收藏提交明确目标态
  await detail.favorite()
  assert.equal(detail.data.r.fav, true)
  const favCall = seenRequests.find(r => r.path === '/households/7/recipes/301/favorite')
  assert.deepEqual(favCall.data, { favorited: true })

  // 4. 访问不存在或无权限的详情 ID 展示空状态
  const missingDetail = createPageInstance('recipe', kitchen.recipe, { id: '999' })
  await missingDetail.syncRemote()
  assert.equal(missingDetail.data.r, null)

  // 5. 编辑冲突保留当前输入并弹出提示，重读最新内容后再次保存成功
  const editUpdate = createPageInstance('edit', editor.edit, { id: '301' })
  await editUpdate.syncRemote()
  serverRevision = 2
  serverRecipe = Object.assign({}, serverRecipe, { revision: 2, cooking_note: '家人先一步改了心得' })
  editUpdate.field({ currentTarget: { dataset: { field: 'note' } }, detail: { value: '我的本地旧版修改' } })
  await editUpdate.saveRecipe()
  assert.equal(editUpdate.data.conflict, true)
  assert.equal(editUpdate.form.note, '我的本地旧版修改')
  assert.equal(modals.pop().confirmText, '重新读取')

  await editUpdate.reloadLatest()
  assert.equal(editUpdate.data.conflict, false)
  assert.equal(editUpdate.form.note, '家人先一步改了心得')
  assert.equal(editUpdate.form.revision, 2)

  editUpdate.field({ currentTarget: { dataset: { field: 'note' } }, detail: { value: '重读后合并的新心得' } })
  await editUpdate.saveRecipe()
  assert.equal(serverRevision, 3)
  assert.equal(serverRecipe.cooking_note, '重读后合并的新心得')
})

test('点菜与餐次安排闭环：共享草稿目标态加减、随机三道、确认冲突与重试、按日分组及待做餐改菜', async t => {
  const toasts = []
  const navigated = []
  const sessionStore = new Map()
  const localStore = new Map()
  const rng = { value: 10 }
  const seenRequests = []

  const catalog = [
    {
      id: '301', household_id: '7', name: '红烧肉', category: '荤菜', difficulty: '中等', base_servings: 3,
      specialty_user_id: '22', specialty_name: '妈妈', revision: 1, total_minutes: 60, times_cooked: 3,
      ingredients: [{ name: '五花肉', quantity: 500, amount: '500', unit: 'g' }],
      steps: [{ step_no: 1, instruction: '慢炖', heat: '小火', minutes: 60, tip: '' }]
    },
    {
      id: '302', household_id: '7', name: '蒜蓉西兰花', category: '素菜', difficulty: '简单', base_servings: 3,
      specialty_user_id: '21', specialty_name: '小雨', revision: 1, total_minutes: 8, times_cooked: 5,
      ingredients: [{ name: '西兰花', quantity: 1, amount: '1', unit: '颗' }],
      steps: [{ step_no: 1, instruction: '快炒', heat: '大火', minutes: 8, tip: '' }]
    },
    {
      id: '303', household_id: '7', name: '海带蛋汤', category: '汤', difficulty: '简单', base_servings: 3,
      specialty_user_id: '23', specialty_name: '外婆', revision: 1, total_minutes: 12, times_cooked: 2,
      ingredients: [{ name: '海带', quantity: 1, amount: '1', unit: '把' }],
      steps: [{ step_no: 1, instruction: '煮开', heat: '中火', minutes: 12, tip: '' }]
    }
  ]

  let serverDraft = {
    id: '501',
    household_id: '7',
    status: 'draft',
    meal_type: 'dinner',
    service_date: null,
    diners: 4,
    revision: 1,
    dishes: []
  }
  const serverMeals = new Map()
  const confirmByReqId = new Map()
  let timeoutNextConfirm = false

  const findCat = id => catalog.find(r => r.id === id)
  const makeDish = (id, addedBy, name, pos) => ({
    recipe_id: id,
    added_by: addedBy,
    added_by_name: name,
    position: pos,
    recipe: findCat(id)
  })

  const api = createClient({
    getAccountInfoSync: () => ({ miniProgram: { envVersion: 'develop' } }),
    getRandomValues: deterministicRandomValues(rng),
    getStorageSync: k => sessionStore.get(k),
    setStorageSync: (k, v) => sessionStore.set(k, v),
    removeStorageSync: k => sessionStore.delete(k),
    request({ url, method, data, success, fail }) {
      const [rawPath] = url.replace('https://api.test/api/v1', '').split('?')
      seenRequests.push({ method, path: rawPath, data })
      const reply = (statusCode, code, message, payload, details = []) =>
        success({ statusCode, data: { code, message, data: payload, details, trace_id: 'tr-' + seenRequests.length } })

      if (method === 'GET' && rawPath === '/households/7/recipes') {
        return reply(200, 'OK', '成功', { items: catalog, next_cursor: null })
      }
      if (method === 'GET' && (rawPath === '/households/7/draft' || rawPath === '/households/7/drafts/501')) {
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'PATCH' && rawPath === '/households/7/draft') {
        if (data.meal_type) serverDraft.meal_type = data.meal_type
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'PUT' && rawPath.startsWith('/households/7/draft/dishes/')) {
        const rid = rawPath.split('/').pop()
        if (!serverDraft.dishes.some(d => d.recipe_id === rid)) {
          serverDraft.dishes.push(makeDish(rid, '21', '小雨', serverDraft.dishes.length + 1))
          serverDraft.revision += 1
        }
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'DELETE' && rawPath.startsWith('/households/7/draft/dishes/')) {
        const rid = rawPath.split('/').pop()
        const before = serverDraft.dishes.length
        serverDraft.dishes = serverDraft.dishes.filter(d => d.recipe_id !== rid).map((d, i) => Object.assign({}, d, { position: i + 1 }))
        if (serverDraft.dishes.length !== before) serverDraft.revision += 1
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'DELETE' && rawPath === '/households/7/draft/dishes') {
        if (serverDraft.dishes.length) {
          serverDraft.dishes = []
          serverDraft.revision += 1
        }
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'POST' && rawPath === '/households/7/draft/random') {
        serverDraft.dishes = catalog.map((r, i) => makeDish(r.id, '21', '小雨', i + 1))
        serverDraft.revision += 1
        return reply(200, 'OK', '成功', serverDraft)
      }
      if (method === 'POST' && rawPath === '/households/7/meals') {
        if (confirmByReqId.has(data.request_id)) {
          return reply(201, 'OK', '已安排', confirmByReqId.get(data.request_id))
        }
        if (data.revision !== serverDraft.revision) {
          return reply(409, 'REVISION_CONFLICT', '内容已被修改，请刷新后重试', null, [
            { field: 'revision', current_revision: serverDraft.revision }
          ])
        }
        const newId = String(600 + serverMeals.size + 1)
        const mealObj = {
          id: newId,
          household_id: '7',
          service_date: data.service_date,
          meal_type: data.meal_type,
          status: 'pending',
          diners: 4,
          revision: 1,
          dish_count: serverDraft.dishes.length,
          total_minutes: 20,
          created_at: '2026-12-04T08:00:00Z',
          dishes: JSON.parse(JSON.stringify(serverDraft.dishes))
        }
        serverMeals.set(newId, mealObj)
        confirmByReqId.set(data.request_id, mealObj)
        serverDraft = Object.assign({}, serverDraft, {
          meal_type: 'dinner',
          service_date: null,
          revision: serverDraft.revision + 1,
          dishes: []
        })
        if (timeoutNextConfirm) {
          timeoutNextConfirm = false
          return fail({ errMsg: 'request:fail timeout' })
        }
        return reply(201, 'OK', '已安排', mealObj)
      }
      if (method === 'GET' && rawPath === '/households/7/meals') {
        return reply(200, 'OK', '成功', { items: Array.from(serverMeals.values()), next_cursor: null })
      }
      if (method === 'GET' && rawPath.startsWith('/households/7/meals/')) {
        const mid = rawPath.split('/').pop()
        const found = serverMeals.get(mid)
        if (!found) return reply(404, 'RESOURCE_NOT_FOUND', '资源不存在', null)
        return reply(200, 'OK', '成功', found)
      }
      if (method === 'PUT' && rawPath.endsWith('/dishes') && rawPath.startsWith('/households/7/meals/')) {
        const mid = rawPath.split('/')[4]
        const target = serverMeals.get(mid)
        if (target.status === 'completed') {
          return reply(409, 'MEAL_COMPLETED', '该餐次已完成，不能再改菜', null)
        }
        if (data.revision !== target.revision) {
          return reply(409, 'REVISION_CONFLICT', '内容已被修改，请刷新后重试', null, [
            { field: 'revision', current_revision: target.revision }
          ])
        }
        target.dishes = data.recipe_ids.map((rid, idx) => {
          const prev = target.dishes.find(d => d.recipe_id === rid)
          return prev
            ? Object.assign({}, prev, { position: idx + 1 })
            : makeDish(rid, '21', '小雨', idx + 1)
        })
        target.dish_count = target.dishes.length
        target.revision += 1
        return reply(200, 'OK', '已更新', target)
      }
      return reply(200, 'OK', '成功', null)
    }
  }, 'https://api.test')
  api.setSession({ user_id: '21', access_token: 'U'.repeat(43) })

  global.wx = {
    getStorageSync: k => localStore.get(k),
    setStorageSync: (k, v) => localStore.set(k, v),
    showToast: ({ title }) => toasts.push(title),
    navigateTo: ({ url }) => navigated.push(['nav', url]),
    redirectTo: ({ url }) => navigated.push(['redirect', url]),
    switchTab: ({ url }) => navigated.push(['tab', url])
  }
  global.getApp = () => ({
    ready: Promise.resolve(),
    account: {
      loggedIn: true,
      ready: true,
      household: { id: '7', name: '林家小灶', owner_id: '22' },
      members: [
        { user_id: '21', display_name: '小雨', self: true },
        { user_id: '22', display_name: '妈妈', self: false }
      ],
      me: '小雨'
    },
    api
  })
  t.after(() => {
    delete global.wx
    delete global.getApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope(api.cacheKey() + '.household.7')
  store.reset()

  // 1. 首页同步菜谱与共享草稿，加减菜走明确目标态，菜谱页看到同一份草稿
  const home = createPageInstance('index', kitchen.index)
  await home.syncRemote()
  assert.equal(home.data.hasRecipes, true)
  assert.equal(home.data.hasArrangements, false)

  await home.toggleDish({ currentTarget: { dataset: { id: '301' } } })
  assert.equal(home.data.rows.length, 1)
  assert.equal(home.data.rows[0].id, '301')
  // 缺少素菜时首页自动推荐蒜蓉西兰花
  assert.equal(home.data.veg.id, '302')

  const recipesPage = createPageInstance('recipes', kitchen.recipes)
  await recipesPage.syncRemote()
  assert.equal(recipesPage.data.sum.count, 1)

  // 随便来三道整单替换草稿
  await home.random()
  assert.equal(home.data.rows.length, 3)

  // 移除一道再测确认冲突与幂等重试
  await home.toggleDish({ currentTarget: { dataset: { id: '303' } } })
  assert.equal(home.data.rows.length, 2)

  // 2. 确认页：选择明天午餐；模拟家人先在后台加菜导致版本冲突，重读保留用户所选日期与餐别
  const confirmPage = createPageInstance('confirm', meals.confirm)
  await confirmPage.syncRemote()
  const targetDay = confirmPage.data.days[1].date
  confirmPage.date({ currentTarget: { dataset: { date: targetDay } } })
  await confirmPage.meal({ currentTarget: { dataset: { value: '午餐' } } })

  serverDraft.dishes.push(makeDish('303', '22', '妈妈', 3))
  serverDraft.revision += 1

  await confirmPage.submit()
  assert.equal(toasts.pop(), '草稿已被家人更新，请核对最新菜品后再确认')
  assert.equal(confirmPage.data.mealDate, targetDay)
  assert.equal(confirmPage.data.mealType, '午餐')
  assert.equal(confirmPage.data.rows.length, 3)

  // 核对后再次提交：模拟首次网络超时，二次点击复用同一 request_id 成功拿到同一餐次 ID 601
  timeoutNextConfirm = true
  await confirmPage.submit()
  assert.equal(toasts.pop(), '请求超时，请检查网络')
  await confirmPage.submit()
  assert.deepEqual(navigated.pop(), ['redirect', '/pages/success/success?id=601'])

  // 3. 继续安排同一天的晚餐（602），再给新草稿加一道菜（互不影响）
  await home.syncRemote()
  assert.equal(home.data.rows.length, 0)
  assert.equal(home.data.hasArrangements, true)
  await home.toggleDish({ currentTarget: { dataset: { id: '303' } } })
  const confirmDinner = createPageInstance('confirm', meals.confirm)
  await confirmDinner.syncRemote()
  confirmDinner.date({ currentTarget: { dataset: { date: targetDay } } })
  await confirmDinner.meal({ currentTarget: { dataset: { value: '晚餐' } } })
  await confirmDinner.submit()
  assert.deepEqual(navigated.pop(), ['redirect', '/pages/success/success?id=602'])

  // 新草稿点一道 302
  await home.toggleDish({ currentTarget: { dataset: { id: '302' } } })

  // 4. 安排页按日期分组、同日午餐排在晚餐前；全选该天再取消午餐，选中集合准确
  const schedulePage = createPageInstance('schedule', meals.schedule)
  await schedulePage.syncRemote()
  assert.equal(schedulePage.data.groups.length, 1)
  assert.deepEqual(schedulePage.data.groups[0].meals.map(m => [m.id, m.mealType]), [
    ['601', '午餐'],
    ['602', '晚餐']
  ])
  schedulePage.select({ currentTarget: { dataset: { date: targetDay } } })
  assert.equal(schedulePage.data.groups[0].all, true)
  schedulePage.select({ currentTarget: { dataset: { id: '601' } } })
  assert.equal(schedulePage.data.groups[0].all, false)
  assert.equal(schedulePage.data.groups[0].some, true)
  assert.deepEqual(schedulePage.data.selected, ['602'])

  // 5. 餐次清单页给待做午餐（601）换菜：不影响晚餐（602）和当前草稿；已完成餐次拒绝改菜
  const menuPage = createPageInstance('menu', meals.menu, { id: '601' })
  await menuPage.syncRemote()
  // 移除一道先把 601 设为 [301, 303]，再用换菜把 301 换成 302
  serverMeals.get('601').dishes = [makeDish('301', '22', '妈妈', 1)]
  await menuPage.syncRemote()
  menuPage.changeDish({ currentTarget: { dataset: { id: '301' } } })
  assert.equal(menuPage.data.sheet, 'pick')
  await menuPage.pickHandler('302')
  assert.deepEqual(menuPage.data.arr.rows.map(r => r.id), ['302'])
  assert.deepEqual(serverMeals.get('602').dishes.map(d => d.recipe_id), ['303'])
  assert.deepEqual(serverDraft.dishes.map(d => d.recipe_id), ['302'])

  // 模拟服务端餐次已完成，再次改菜收到拒绝提示并刷新为已完成态
  serverMeals.get('601').status = 'completed'
  serverMeals.get('601').completed_at = '2026-12-05T05:00:00Z'
  await menuPage.pickHandler('303')
  assert.equal(toasts.pop(), '该餐次已完成，不能再改菜')
  assert.equal(menuPage.data.arr.completed, true)
})
