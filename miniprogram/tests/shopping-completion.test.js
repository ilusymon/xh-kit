const test = require('node:test')
const assert = require('node:assert/strict')
const store = require('../model/store')
const pageFactory = require('../shared/page')
const { createClient } = require('../shared/request')
const meals = require('../features/meals')
const kitchen = require('../features/kitchen')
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

test('R26–R32 多餐合并采购清单：调人数、常备切换、部分已买、顺便带归属餐及分享冷启动权限', async t => {
  const sessionStore = new Map()
  const localStore = new Map()
  const toasts = []
  const rng = { value: 200 }
  const seen = []

  let currentDiners = 4
  let pantryNames = ['盐']
  let gingerCheckedAll = false
  let extras = [
    { id: '901', meal_id: '501', label: '牛奶', added_by: '21', added_by_name: '妈妈', checked: false }
  ]

  function buildServerShopList(mealIds) {
    const groups = [{
      category: '蔬菜豆制品',
      items: [{
        ingredient_id: '2',
        name: '姜',
        shop_category: '蔬菜豆制品',
        amounts: [{ unit: '片', quantity: currentDiners, display: `${currentDiners} 片` }, { unit: '块', quantity: 1, display: '1 块' }],
        display_amount: `${currentDiners} 片 + 1 块`,
        source_dishes: ['红烧肉', '清炖鸡汤'],
        source_meal_ids: mealIds,
        checked_meal_ids: gingerCheckedAll ? mealIds : ['501'],
        check_state: gingerCheckedAll ? 'all' : (mealIds.length > 1 ? 'partial' : 'all'),
        checked: gingerCheckedAll || mealIds.length === 1,
        is_pantry: false
      }]
    }]
    if (!pantryNames.includes('蒜')) {
      groups[0].items.push({
        ingredient_id: '3',
        name: '蒜',
        shop_category: '蔬菜豆制品',
        amounts: [{ unit: '瓣', quantity: 3, display: '3 瓣' }],
        display_amount: '3 瓣',
        source_dishes: ['清炖鸡汤'],
        source_meal_ids: ['502'],
        checked_meal_ids: [],
        check_state: 'none',
        checked: false,
        is_pantry: false
      })
    }
    const pantryItems = pantryNames.includes('蒜') ? [{
      ingredient_id: '3',
      name: '蒜',
      shop_category: '蔬菜豆制品',
      amounts: [{ unit: '瓣', quantity: 3, display: '3 瓣' }],
      display_amount: '3 瓣',
      source_dishes: ['清炖鸡汤'],
      source_meal_ids: ['502'],
      checked_meal_ids: [],
      check_state: 'none',
      checked: false,
      is_pantry: true
    }] : []
    const needCount = groups[0].items.length
    const autoDone = groups[0].items.filter(i => i.checked).length
    const exDone = extras.filter(e => e.checked).length
    const total = needCount + extras.length
    const done = autoDone + exDone
    return {
      household_id: '10',
      household_name: '林家小灶',
      meals: mealIds.map((id, idx) => ({
        id,
        service_date: store.today(),
        meal_type: idx === 0 ? 'lunch' : 'dinner',
        status: 'pending',
        diners: currentDiners,
        dish_count: 1
      })),
      diners: currentDiners,
      uniform_diners: true,
      groups,
      pantry_items: pantryItems,
      pantry_names: pantryNames.slice(),
      extras: extras.slice(),
      total,
      done,
      left: total - done
    }
  }

  let currentUserToken = 'tok-member'
  const api = createClient({
    getAccountInfoSync: () => ({ miniProgram: { envVersion: 'develop' } }),
    getRandomValues: deterministicRandomValues(rng),
    getStorageSync: k => sessionStore.get(k),
    setStorageSync: (k, v) => sessionStore.set(k, v),
    removeStorageSync: k => sessionStore.delete(k),
    request({ url, method, data, header, success }) {
      const [rawPath, rawQuery] = url.replace('https://api.test/api/v1', '').split('?')
      seen.push(method + ' ' + rawPath + (rawQuery ? '?' + rawQuery : ''))
      const reply = (statusCode, code, message, payload) =>
        success({ statusCode, data: { code, message, data: payload, details: [], trace_id: 'tr-shop-' + seen.length } })

      if (method === 'GET' && rawPath === '/households/10/shopping') {
        const ids = (data && data.meal_ids ? String(data.meal_ids).split(',') : ['501', '502']).filter(Boolean)
        return reply(200, 'OK', '成功', buildServerShopList(ids))
      }
      if (method === 'GET' && rawPath.startsWith('/households/10/meals/')) {
        const id = rawPath.split('/').pop()
        return reply(200, 'OK', '成功', {
          id,
          household_id: '10',
          service_date: store.today(),
          meal_type: id === '501' ? 'lunch' : 'dinner',
          status: 'pending',
          diners: currentDiners,
          revision: 1,
          created_at: '2026-12-07T02:00:00Z',
          dishes: [{
            recipe_id: id === '501' ? '101' : '102',
            added_by: '21',
            added_by_name: '妈妈',
            position: 1,
            recipe: {
              id: id === '501' ? '101' : '102',
              household_id: '10',
              name: id === '501' ? '红烧肉' : '清炖鸡汤',
              category: '荤菜',
              difficulty: '中等',
              base_servings: 4,
              cooking_note: '',
              created_by: '21',
              specialty_user_id: '21',
              specialty_name: '妈妈',
              revision: 1,
              total_minutes: 30,
              times_cooked: 0,
              favorited: false,
              ingredients: [],
              steps: [{ step_no: 1, instruction: '炖', heat: '小火', minutes: 30, tip: '' }]
            }
          }]
        })
      }
      if (method === 'PUT' && rawPath === '/households/10/meals/diners') {
        currentDiners = data.diners
        return reply(200, 'OK', '已更新', buildServerShopList(data.meal_ids))
      }
      if (method === 'PUT' && rawPath === '/households/10/shopping/checks') {
        gingerCheckedAll = Boolean(data.checked)
        return reply(200, 'OK', '已更新', buildServerShopList(data.meal_ids))
      }
      if (method === 'PUT' && rawPath === '/households/10/pantry') {
        if (!pantryNames.includes(data.name)) pantryNames.push(data.name)
        return reply(200, 'OK', '已更新', { items: pantryNames.slice() })
      }
      if (method === 'DELETE' && rawPath === '/households/10/pantry') {
        const params = new URLSearchParams(rawQuery || '')
        pantryNames = pantryNames.filter(n => n !== params.get('name'))
        return reply(200, 'OK', '已更新', { items: pantryNames.slice() })
      }
      if (method === 'POST' && rawPath === '/households/10/meals/502/extras') {
        const created = { id: '902', meal_id: '502', label: data.label, added_by: '21', added_by_name: '妈妈', checked: false }
        extras.push(created)
        return reply(201, 'OK', '已添加', created)
      }
      if (method === 'PUT' && rawPath === '/households/10/meals/502/extras/902/check') {
        const target = extras.find(e => e.id === '902')
        if (target) target.checked = Boolean(data.checked)
        return reply(200, 'OK', '已更新', target)
      }
      if (method === 'DELETE' && rawPath === '/households/10/meals/502/extras/902') {
        extras = extras.filter(e => e.id !== '902')
        return reply(200, 'OK', '已删除', { id: '902' })
      }
      if (method === 'POST' && rawPath === '/households/10/shopping-shares') {
        return reply(201, 'OK', '已生成', {
          token: 'SHOP_SHARE_TOKEN_43CHARS_123456789012345678',
          household_id: '10',
          meal_ids: data.meal_ids
        })
      }
      if (method === 'GET' && rawPath === '/shopping-shares/SHOP_SHARE_TOKEN_43CHARS_123456789012345678') {
        if (header.Authorization === 'Bearer tok-outsider') {
          return reply(403, 'HOUSEHOLD_FORBIDDEN', '没有该家庭的访问权限', null)
        }
        return reply(200, 'OK', '成功', {
          token: 'SHOP_SHARE_TOKEN_43CHARS_123456789012345678',
          valid: true,
          resolved_from_draft: true,
          household_id: '10',
          household_name: '林家小灶',
          list: buildServerShopList(['501', '502'])
        })
      }
      return reply(404, 'RESOURCE_NOT_FOUND', 'not found ' + method + ' ' + rawPath, null)
    }
  }, 'https://api.test')

  api.setSession({ access_token: currentUserToken, user_id: '21', nickname: '妈妈' })

  const prevWx = global.wx
  const prevGetApp = global.getApp
  global.wx = {
    getStorageSync: k => localStore.get(k),
    setStorageSync: (k, v) => localStore.set(k, v),
    showToast: ({ title }) => toasts.push(title),
    navigateTo: () => {},
    redirectTo: () => {},
    switchTab: () => {}
  }
  global.getApp = () => ({
    api,
    ready: Promise.resolve(),
    account: { household: { id: '10', name: '林家小灶', owner_id: '21' }, members: [{ user_id: '21', display_name: '妈妈' }], me: '妈妈' }
  })
  t.after(() => {
    global.wx = prevWx
    global.getApp = prevGetApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope('test.shop.10')
  store.reset()

  // 1. Multi-meal shopping list load & partial check display
  const shopPage = createPageInstance('shop', meals.shop, { arr: '501,502' })
  await shopPage.syncRemote()
  assert.equal(shopPage.data.diners, 4)
  assert.match(shopPage.data.dinersScopeNote, /2 餐/)
  assert.equal(shopPage.data.mealOptions.length, 2)
  const ginger = shopPage.data.sh.need.find(r => r.name === '姜')
  assert.equal(ginger.partial, true)
  assert.equal(ginger.bought, false)
  assert.equal(ginger.amt, '4 片 + 1 块')

  // 2. Batch adjust diners (+2 -> 6)
  await shopPage.adjust({ currentTarget: { dataset: { delta: 2 } } })
  assert.equal(shopPage.data.diners, 6)
  assert.equal(shopPage.data.sh.need.find(r => r.name === '姜').amt, '6 片 + 1 块')

  // 3. Check partial item -> marks all selected meals checked
  await shopPage.check({ currentTarget: { dataset: { ingredientId: '2', bought: false } } })
  assert.equal(shopPage.data.sh.need.find(r => r.name === '姜').bought, true)
  assert.equal(shopPage.data.sh.need.find(r => r.name === '姜').partial, false)

  // 4. Mark 蒜 as pantry -> moves out of buy list, then 用完了 moves it back
  await shopPage.pantry({ currentTarget: { dataset: { name: '蒜' } } })
  assert.equal(shopPage.data.sh.pantry.some(r => r.name === '蒜'), true)
  assert.equal(shopPage.data.sh.need.some(r => r.name === '蒜'), false)
  await shopPage.pantry({ currentTarget: { dataset: { name: '蒜' } } })
  assert.equal(shopPage.data.sh.need.some(r => r.name === '蒜'), true)

  // 5. Add extra to meal 502, check it, delete it
  shopPage.pickExtraMeal({ currentTarget: { dataset: { id: '502' } } })
  shopPage.typeExtra({ detail: { value: '酸奶' } })
  await shopPage.addExtra()
  assert.equal(shopPage.data.sh.extras.some(e => e.name === '酸奶' && e.mealId === '502'), true)
  await shopPage.check({ currentTarget: { dataset: { extraId: '902', mealId: '502', bought: false } } })
  assert.equal(shopPage.data.sh.extras.find(e => e.extraId === '902').bought, true)
  await shopPage.removeExtra({ currentTarget: { dataset: { extraId: '902', mealId: '502', name: '酸奶' } } })
  assert.equal(shopPage.data.sh.extras.some(e => e.extraId === '902'), false)

  // 6. Create shareable shopping card & verify onShareAppMessage path
  await shopPage.share()
  assert.equal(shopPage.data.sheet, 'share')
  const shareMsg = shopPage.onShareAppMessage()
  assert.equal(shareMsg.path, '/pages/shop/shop?share=SHOP_SHARE_TOKEN_43CHARS_123456789012345678')

  // 7. Cold-start open share as member (resolved_from_draft banner)
  const sharedShop = createPageInstance('shop', meals.shop, { share: 'SHOP_SHARE_TOKEN_43CHARS_123456789012345678' })
  await sharedShop.syncRemote()
  assert.equal(sharedShop.data.resolvedFromDraft, true)
  assert.equal(sharedShop.data.shareBlocked, '')
  assert.equal(sharedShop.data.hasContent, true)

  // 8. Cold-start open share as outsider -> 403 blocked
  api.setSession({ access_token: 'tok-outsider', user_id: '99', nickname: '外人' })
  const outsiderShop = createPageInstance('shop', meals.shop, { share: 'SHOP_SHARE_TOKEN_43CHARS_123456789012345678' })
  await outsiderShop.syncRemote()
  assert.match(outsiderShop.data.shareBlocked, /不是这个家庭的成员/)
  assert.equal(outsiderShop.data.rows.length, 0)
})

test('R33–R37 餐次完成冻结快照、归档后可读、同名成员按ID统计、首页推荐及餐后记录卡分享', async t => {
  const sessionStore = new Map()
  const localStore = new Map()
  const toasts = []
  const modals = []
  const rng = { value: 300 }

  let mealCompleted = false
  let recipeArchived = false
  let completedRevision = 1
  const today = store.today()

  const frozenDishRecipe = {
    id: '101',
    household_id: '10',
    name: '红烧肉',
    category: '荤菜',
    difficulty: '中等',
    base_servings: 3,
    cooking_note: '原版做法',
    created_by: '21',
    specialty_user_id: '21',
    specialty_name: '大厨',
    revision: 1,
    total_minutes: 55,
    times_cooked: 1,
    last_cooked_at: '2026-12-07T04:00:00Z',
    favorited: false,
    ingredients: [{ name: '五花肉', quantity: 450, amount: '450', unit: '克' }],
    steps: [{ step_no: 1, instruction: '小火慢炖', heat: '小火', minutes: 55, tip: '' }]
  }

  const vegQuickRecipe = {
    id: '102',
    household_id: '10',
    name: '蒜蓉青菜',
    category: '素菜',
    difficulty: '简单',
    base_servings: 3,
    cooking_note: '',
    created_by: '22',
    specialty_user_id: '22',
    specialty_name: '大厨',
    revision: 1,
    total_minutes: 10,
    times_cooked: 3,
    last_cooked_at: '2026-11-20T04:00:00Z',
    favorited: false,
    ingredients: [{ name: '青菜', quantity: 300, amount: '300', unit: 'g' }],
    steps: [{ step_no: 1, instruction: '快炒', heat: '大火', minutes: 10, tip: '' }]
  }

  const buildMealPayload = () => ({
    id: '501',
    household_id: '10',
    service_date: today,
    meal_type: 'dinner',
    status: mealCompleted ? 'completed' : 'pending',
    diners: 4,
    revision: completedRevision,
    created_at: '2026-12-07T02:00:00Z',
    completed_at: mealCompleted ? '2026-12-07T10:30:00Z' : null,
    dishes: [{
      recipe_id: '101',
      added_by: '21',
      added_by_name: '大厨',
      position: 1,
      recipe: frozenDishRecipe
    }]
  })

  const api = createClient({
    getAccountInfoSync: () => ({ miniProgram: { envVersion: 'develop' } }),
    getRandomValues: deterministicRandomValues(rng),
    getStorageSync: k => sessionStore.get(k),
    setStorageSync: (k, v) => sessionStore.set(k, v),
    removeStorageSync: k => sessionStore.delete(k),
    request({ url, method, data, header, success }) {
      const [rawPath] = url.replace('https://api.test/api/v1', '').split('?')
      const reply = (statusCode, code, message, payload) =>
        success({ statusCode, data: { code, message, data: payload, details: [], trace_id: 'tr-comp-' + rng.value } })

      if (method === 'GET' && rawPath === '/households/10/meals/501') {
        return reply(200, 'OK', '成功', buildMealPayload())
      }
      if (method === 'GET' && rawPath === '/households/10/meals') {
        return reply(200, 'OK', '成功', { items: mealCompleted ? [buildMealPayload()] : [], next_cursor: null })
      }
      if (method === 'GET' && rawPath === '/households/10/recipes') {
        const items = recipeArchived ? [vegQuickRecipe] : [frozenDishRecipe, vegQuickRecipe]
        return reply(200, 'OK', '成功', { items, next_cursor: null })
      }
      if (method === 'GET' && rawPath === '/households/10/recipes/101') {
        if (recipeArchived) return reply(404, 'RESOURCE_NOT_FOUND', '资源不存在', null)
        return reply(200, 'OK', '成功', frozenDishRecipe)
      }
      if (method === 'GET' && rawPath === '/households/10/draft') {
        return reply(200, 'OK', '成功', {
          id: '500',
          household_id: '10',
          status: 'draft',
          meal_type: 'dinner',
          service_date: null,
          diners: 4,
          revision: 1,
          dishes: [{ recipe_id: '101', added_by: '21', added_by_name: '大厨', position: 1, recipe: frozenDishRecipe }]
        })
      }
      if (method === 'GET' && rawPath === '/households/10/shopping') {
        return reply(200, 'OK', '成功', {
          household_id: '10',
          household_name: '林家小灶',
          meals: [{ id: '501', service_date: today, meal_type: 'dinner', status: 'pending', diners: 4, dish_count: 1 }],
          diners: 4,
          uniform_diners: true,
          groups: [{ category: '肉禽蛋', items: [{ ingredient_id: '10', name: '五花肉', shop_category: '肉禽蛋', amounts: [], display_amount: '600克', source_dishes: ['红烧肉'], source_meal_ids: ['501'], checked_meal_ids: [], check_state: 'none', checked: false, is_pantry: false }] }],
          pantry_items: [],
          pantry_names: ['盐'],
          extras: [],
          total: 1,
          done: 0,
          left: 1
        })
      }
      if (method === 'PUT' && rawPath === '/households/10/meals/501/completion') {
        assert.ok(data.request_id)
        assert.equal(data.revision, 1)
        mealCompleted = true
        completedRevision = 2
        return reply(200, 'OK', '已完成', {
          id: '501',
          status: 'completed',
          revision: 2,
          completed_at: '2026-12-07T10:30:00Z',
          meal: buildMealPayload()
        })
      }
      if (method === 'POST' && rawPath === '/households/10/meals/501/shares') {
        return reply(201, 'OK', '已生成', {
          token: 'REC_SHARE_TOKEN_43CHARS_1234567890123456789',
          household_id: '10',
          household_name: '林家小灶',
          meal_id: '501',
          cook_count: 5,
          meal: buildMealPayload()
        })
      }
      if (method === 'GET' && rawPath === '/meal-shares/REC_SHARE_TOKEN_43CHARS_1234567890123456789') {
        if (header.Authorization === 'Bearer tok-outsider') {
          return reply(403, 'HOUSEHOLD_FORBIDDEN', '没有该家庭的访问权限', null)
        }
        return reply(200, 'OK', '成功', {
          token: 'REC_SHARE_TOKEN_43CHARS_1234567890123456789',
          household_id: '10',
          household_name: '林家小灶',
          meal_id: '501',
          cook_count: 5,
          meal: buildMealPayload()
        })
      }
      if (method === 'GET' && rawPath === '/personal/note-stats') return reply(200, 'OK', '成功', {notes:0, likes:0, favorites:0})
      if (method === 'GET' && rawPath === '/households/10/stats') {
        return reply(200, 'OK', '成功', {
          household_id: '10',
          household_name: '林家小灶',
          recipe_count: recipeArchived ? 1 : 2,
          cook_count: mealCompleted ? 5 : 4,
          top_recipes: [{
            recipe_id: '102',
            name: '蒜蓉青菜',
            category: '素菜',
            specialty_user_id: '22',
            specialty_name: '大厨',
            times_cooked: 3,
            last_cooked_at: '2026-11-20T04:00:00Z'
          }],
          members: [
            { user_id: '21', display_name: '大厨', cooking_bio: '', is_owner: true, specialty_count: 1, made_count: 1 },
            { user_id: '22', display_name: '大厨', cooking_bio: '', is_owner: false, specialty_count: 1, made_count: 3 }
          ]
        })
      }
      if (method === 'GET' && rawPath === '/households/10/pantry') {
        return reply(200, 'OK', '成功', { items: ['盐', '生抽'] })
      }
      if (method === 'PUT' && rawPath === '/households/10/pantry') {
        return reply(200, 'OK', '已更新', { items: ['盐', '生抽', data.name] })
      }
      if (method === 'GET' && rawPath === '/households/current') {
        return reply(200, 'OK', '成功', { id: '10', name: '林家小灶', owner_id: '21', pantry: ['盐', '生抽'] })
      }
      if (method === 'GET' && rawPath === '/households') {
        return reply(200, 'OK', '成功', { items: [{ id: '10', name: '林家小灶', owner_id: '21' }], next_cursor: null })
      }
      if (method === 'GET' && rawPath === '/households/10/members') {
        return reply(200, 'OK', '成功', {
          items: [
            { user_id: '21', display_name: '大厨', cooking_bio: '', is_owner: true },
            { user_id: '22', display_name: '大厨', cooking_bio: '', is_owner: false }
          ],
          next_cursor: null
        })
      }
      if (method === 'GET' && rawPath === '/households/10/members/21') {
        return reply(200, 'OK', '成功', { user_id: '21', display_name: '大厨', cooking_bio: '', is_owner: true })
      }
      return reply(404, 'RESOURCE_NOT_FOUND', 'not found ' + method + ' ' + rawPath, null)
    }
  }, 'https://api.test')

  api.setSession({ access_token: 'tok-owner', user_id: '21', nickname: '大厨' })

  const prevWx = global.wx
  const prevGetApp = global.getApp
  global.wx = {
    getStorageSync: k => localStore.get(k),
    setStorageSync: (k, v) => localStore.set(k, v),
    showToast: ({ title }) => toasts.push(title),
    showModal: opts => {
      modals.push(opts)
      opts.success({ confirm: true })
    },
    navigateTo: () => {},
    redirectTo: () => {},
    switchTab: () => {}
  }
  global.getApp = () => ({
    api,
    ready: Promise.resolve(),
    account: {
      household: { id: '10', name: '林家小灶', owner_id: '21' },
      members: [
        { user_id: '21', display_name: '大厨', is_owner: true },
        { user_id: '22', display_name: '大厨', is_owner: false }
      ],
      me: '大厨'
    }
  })
  t.after(() => {
    global.wx = prevWx
    global.getApp = prevGetApp
    store.setScope(store.GUEST_SCOPE)
  })

  store.setScope('test.comp.10')
  store.reset()

  // 1. Complete meal 501 on menu page (R33 + R37)
  const menuPage = createPageInstance('menu', meals.menu, { id: '501' })
  await menuPage.syncRemote()
  assert.equal(menuPage.data.sh.left, 1)
  menuPage.finish()
  // Confirm modal mentions 1 unbought item
  assert.match(modals[0].content, /还有 1 样没勾/)
  // Wait for async modal confirm completion
  await new Promise(resolve => setTimeout(resolve, 20))
  assert.equal(menuPage.data.sheet, 'record')
  assert.equal(menuPage.data.cookCount, 5)
  assert.equal(menuPage.data.recordHouseholdName, '林家小灶')
  const recShare = menuPage.onShareAppMessage()
  assert.equal(recShare.path, '/pages/menu/menu?share=REC_SHARE_TOKEN_43CHARS_1234567890123456789')

  // 2. Archive recipe 101 -> direct detail returns archived/empty, shared record & snapshot detail still work! (R34 + R37)
  recipeArchived = true
  const directRecipe = createPageInstance('recipe', kitchen.recipe, { id: '101' })
  await directRecipe.syncRemote()
  assert.equal(directRecipe.data.r, null)

  const sharedMenu = createPageInstance('menu', meals.menu, { share: 'REC_SHARE_TOKEN_43CHARS_1234567890123456789' })
  await sharedMenu.syncRemote()
  assert.equal(sharedMenu.data.shareBlocked, '')
  assert.equal(sharedMenu.data.arr.rows[0].name, '红烧肉')

  const sharedRecipe = createPageInstance('recipe', kitchen.recipe, { id: '101', share: 'REC_SHARE_TOKEN_43CHARS_1234567890123456789' })
  await sharedRecipe.syncRemote()
  assert.equal(sharedRecipe.data.historical, true)
  assert.equal(sharedRecipe.data.r.name, '红烧肉')
  assert.equal(sharedRecipe.data.r.materials[0].name, '五花肉')

  // 3. Outsider opening record share gets 403 blocked (R37)
  api.setSession({ access_token: 'tok-outsider', user_id: '99', nickname: '外人' })
  const outsiderMenu = createPageInstance('menu', meals.menu, { share: 'REC_SHARE_TOKEN_43CHARS_1234567890123456789' })
  await outsiderMenu.syncRemote()
  assert.match(outsiderMenu.data.shareBlocked, /不是这个家庭的成员/)
  assert.equal(outsiderMenu.data.arr, null)

  // Restore owner session for R35 & R36 checks
  api.setSession({ access_token: 'tok-owner', user_id: '21', nickname: '大厨' })

  // 4. R35: Profile page stats distinguish same-name members by user_id & persist pantry
  const mePage = createPageInstance('me', profile.me)
  await mePage.refresh()
  assert.equal(mePage.data.stats[1].value, 5) // cook_count
  assert.equal(mePage.data.top[0].name, '蒜蓉青菜')
  const m21 = mePage.data.members.find(m => m.user_id === '21')
  const m22 = mePage.data.members.find(m => m.user_id === '22')
  assert.equal(m21.madeCount, 1)
  assert.equal(m22.madeCount, 3)
  mePage.inputPantry({ detail: { value: '花椒' } })
  await mePage.addPantry()
  assert.equal(mePage.data.pantry.includes('花椒'), true)

  // 5. R36: Home page real recommendations (quick, veg, old, todayMeals)
  recipeArchived = false
  const homePage = createPageInstance('index', kitchen.index)
  await homePage.syncRemote()
  assert.equal(homePage.data.todayMeals.length, 1)
  assert.equal(homePage.data.quick.some(r => r.id === '102'), true)
  assert.equal(homePage.data.veg && homePage.data.veg.id, '102')
  assert.equal(homePage.data.old[0].id, '102') // oldest cooked first
})
