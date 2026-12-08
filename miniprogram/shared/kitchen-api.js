const { listAll, hasSession } = require('./household')

const SHANGHAI_OFFSET_MS = 8 * 3600 * 1000

const MEAL_TYPE_TO_WIRE = {
  '早餐': 'breakfast',
  '午餐': 'lunch',
  '晚餐': 'dinner',
  '加餐': 'snack'
}

const WIRE_TO_MEAL_TYPE = {
  breakfast: '早餐',
  lunch: '午餐',
  dinner: '晚餐',
  snack: '加餐'
}

function shanghaiDate(value) {
  if (typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return value
  }
  const ms = value == null || value === ''
    ? Date.now()
    : (typeof value === 'number' ? value : Date.parse(value))
  if (Number.isNaN(ms)) return ''
  const date = new Date(ms + SHANGHAI_OFFSET_MS)
  return [
    date.getUTCFullYear(),
    date.getUTCMonth() + 1,
    date.getUTCDate()
  ].map(n => String(n).padStart(2, '0')).join('-')
}

function toWireMealType(label) {
  return MEAL_TYPE_TO_WIRE[label] || label || 'dinner'
}

function fromWireMealType(wire) {
  return WIRE_TO_MEAL_TYPE[wire] || wire || '晚餐'
}

function isStrictPositiveNumber(raw) {
  const s = String(raw ?? '').trim()
  if (!s) return false
  const n = Number(s)
  return Number.isFinite(n) && n > 0 && String(n) === s
}

function fromServerRecipe(r) {
  if (!r) return null
  const coverKey = r.cover_key || null
  const img = r.cover_url || coverKey || null
  return {
    id: String(r.id),
    revision: Number(r.revision) || 1,
    name: r.name || '',
    who: r.specialty_name || '',
    specialtyUserId: r.specialty_user_id ? String(r.specialty_user_id) : '',
    createdBy: r.specialty_name || '',
    createdByUserId: r.created_by ? String(r.created_by) : '',
    cat: r.category || '荤菜',
    level: r.difficulty || '简单',
    base: Number(r.base_servings) || 3,
    img,
    cover_key: coverKey,
    note: r.cooking_note || '',
    source: r.source_note_id ? 'discover' : 'family',
    from: r.source_note_id ? (r.specialty_name || '') : '',
    made: Number(r.times_cooked) || 0,
    last: r.last_cooked_at ? shanghaiDate(r.last_cooked_at) : null,
    fav: Boolean(r.favorited),
    ingredients: (r.ingredients || []).map(item => {
      const amount = item.amount != null && item.amount !== ''
        ? String(item.amount)
        : (item.quantity != null ? String(item.quantity) : (item.quantity_text || '适量'))
      return [item.name || '', amount, item.unit || '']
    }),
    steps: (r.steps || []).map(st => ({
      t: st.instruction || '',
      heat: st.heat || '中火',
      min: Number(st.minutes) || 1,
      tip: st.tip || ''
    }))
  }
}

function toServerRecipePayload(form, members = [], currentUserId = '') {
  let specialtyId = form.specialtyUserId ? String(form.specialtyUserId) : ''
  if (Array.isArray(members) && members.length) {
    const matchedByName = members.find(m => m.display_name === form.who)
    if (matchedByName && matchedByName.user_id) {
      specialtyId = String(matchedByName.user_id)
    } else if (specialtyId && !members.some(m => String(m.user_id) === specialtyId)) {
      specialtyId = ''
    }
  }
  if (!specialtyId && currentUserId) {
    specialtyId = String(currentUserId)
  }

  let coverKey = form.cover_key || null
  if (!coverKey && form.img && /^[\w-]+$/.test(form.img)) {
    coverKey = form.img
  }

  const ingredients = (form.ingredients || []).map(([rawName, rawAmount, rawUnit]) => {
    const name = String(rawName || '').trim()
    const amount = String(rawAmount || '').trim()
    const unit = String(rawUnit || '').trim()
    if (isStrictPositiveNumber(amount)) {
      return { name, quantity: Number(amount), unit }
    }
    return { name, quantity_text: amount || '适量', unit }
  })

  const steps = (form.steps || []).map(st => ({
    instruction: String(st.t || '').trim(),
    heat: st.heat || '中火',
    minutes: Math.max(1, Math.round(Number(st.min) || 1)),
    tip: String(st.tip || '').trim()
  }))

  const payload = {
    name: String(form.name || '').trim(),
    category: form.cat || '荤菜',
    difficulty: form.level || '简单',
    base_servings: Number(form.base) || 3,
    cover_key: coverKey,
    cooking_note: String(form.note || '').trim(),
    ingredients,
    steps
  }
  if (specialtyId) {
    payload.specialty_user_id = specialtyId
  }
  return payload
}

function upsertRecipes(store, list, replaceAll = false) {
  const mapped = (list || []).map(fromServerRecipe).filter(Boolean)
  store.change(data => {
    if (replaceAll) {
      data.recipes = mapped
      return
    }
    mapped.forEach(item => {
      const idx = data.recipes.findIndex(r => r.id === item.id)
      if (idx >= 0) data.recipes.splice(idx, 1, item)
      else data.recipes.push(item)
    })
  })
  return mapped
}

function applyDraft(store, draft, options = {}) {
  if (!draft) return null
  const embedded = (draft.dishes || []).map(d => d.recipe).filter(Boolean)
  if (embedded.length) {
    upsertRecipes(store, embedded, false)
  }
  store.change(data => {
    data.draftId = draft.id ? String(draft.id) : ''
    data.draftRevision = Number(draft.revision) || 1
    if (!options.keepSelection) {
      if (draft.meal_type) data.mealType = fromWireMealType(draft.meal_type)
      if (draft.service_date) data.mealDate = draft.service_date
    }
    data.tonight = (draft.dishes || []).map(d => ({
      id: String(d.recipe_id),
      by: d.added_by_name || '我',
      addedBy: d.added_by ? String(d.added_by) : ''
    }))
  })
  return draft
}

function mapMealToArrangement(store, m) {
  if (!m) return null
  const embedded = (m.dishes || []).map(d => d.recipe).filter(Boolean)
  if (m.status !== 'completed' && embedded.length) {
    upsertRecipes(store, embedded, false)
  }
  return {
    id: String(m.id),
    revision: Number(m.revision) || 1,
    mealType: fromWireMealType(m.meal_type),
    wireMealType: m.meal_type || 'dinner',
    date: m.service_date || shanghaiDate(),
    status: m.status || 'pending',
    diners: Number(m.diners) || 4,
    createdAt: m.created_at ? shanghaiDate(m.created_at) : shanghaiDate(),
    completed: m.status === 'completed',
    completedAt: m.completed_at ? shanghaiDate(m.completed_at) : null,
    dishIds: (m.dishes || []).map(d => ({
      id: String(d.recipe_id),
      by: d.added_by_name || '我',
      addedBy: d.added_by ? String(d.added_by) : ''
    })),
    snapshot: m.status === 'completed'
      ? embedded.map(fromServerRecipe).filter(Boolean)
      : undefined
  }
}

function upsertMeals(store, meals, replaceAll = false) {
  const mapped = (meals || []).map(m => mapMealToArrangement(store, m)).filter(Boolean)
  store.change(data => {
    if (replaceAll) {
      data.arrangements = mapped
      return
    }
    mapped.forEach(arr => {
      const idx = data.arrangements.findIndex(item => item.id === arr.id)
      if (idx >= 0) data.arrangements.splice(idx, 1, arr)
      else data.arrangements.push(arr)
    })
  })
  return mapped
}

let personalLoadPromise = null

function getHouseholdContext() {
  const app = typeof getApp === 'function' ? getApp() : null
  const api = app && app.api
  const loggedIn = hasSession(api)
  const userId = (loggedIn && api && api.getSession && api.getSession()?.user_id) ? String(api.getSession().user_id) : ''
  const household = loggedIn && app && app.account ? app.account.household : null
  const personal = loggedIn && app && app.account && app.account.personalKitchen && app.account.personalKitchen.ownerUserId === userId
    ? app.account.personalKitchen
    : null
  const hid = household && household.id
    ? String(household.id)
    : (personal && personal.id ? String(personal.id) : '')
  const members = household && app && app.account && Array.isArray(app.account.members) && app.account.members.length
    ? app.account.members
    : (personal ? [{ user_id: userId, display_name: personal.display_name || '我', self: true }] : [])
  return { app, api, loggedIn, household, personalKitchen: personal, isPersonal: !household, hid, userId, members }
}

async function resolveKitchenContext(store) {
  const ctx = getHouseholdContext()
  if (!ctx.loggedIn || !ctx.api || typeof ctx.api.request !== 'function') {
    return ctx
  }
  if (ctx.hid) {
    return ctx
  }
  if (!personalLoadPromise) {
    const expectedUser = ctx.userId
    personalLoadPromise = ctx.api.request({ path: '/personal/kitchen' })
      .then(res => {
        const pk = res && res.data
        if (pk && pk.id && ctx.app) {
          if (!ctx.app.account) ctx.app.account = {}
          ctx.app.account.personalKitchen = Object.assign({}, pk, { ownerUserId: expectedUser })
          if (store && Array.isArray(pk.pantry) && pk.pantry.length && !store.get().pantry.length) {
            store.change(data => { data.pantry = pk.pantry.slice() })
          }
        }
        return pk
      })
      .finally(() => {
        personalLoadPromise = null
      })
  }
  await personalLoadPromise
  return getHouseholdContext()
}

async function listPaginated(api, path, query = {}) {
  const items = []
  let cursor
  do {
    const data = Object.assign({}, query)
    if (cursor) data.cursor = cursor
    const res = await api.request({ path, data })
    const pageItems = res && res.data && Array.isArray(res.data.items) ? res.data.items : []
    items.push(...pageItems)
    cursor = res && res.data ? res.data.next_cursor : null
  } while (cursor)
  return items
}

async function syncRecipes(store, params = {}) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return []
  const query = {}
  if (params.category) query.category = params.category
  if (params.q) query.q = params.q
  if (params.favorited) query.favorited = 'true'
  const items = await listPaginated(api, `/households/${hid}/recipes`, query)
  const unfiltered = !params.category && !params.q && !params.favorited
  return upsertRecipes(store, items, unfiltered)
}

async function fetchRecipeDetail(store, recipeId, servings) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid || !recipeId) return null
  const data = servings ? { servings } : {}
  const res = await api.request({ path: `/households/${hid}/recipes/${recipeId}`, data })
  const mapped = fromServerRecipe(res.data)
  if (mapped) upsertRecipes(store, [res.data], false)
  return mapped
}

async function syncDraft(store, options = {}) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return null
  if (options.draftId) {
    try {
      const res = await api.request({ path: `/households/${hid}/drafts/${options.draftId}` })
      return applyDraft(store, res.data, options)
    } catch (error) {
      if (!error || error.code !== 'RESOURCE_NOT_FOUND') throw error
    }
  }
  const res = await api.request({ path: `/households/${hid}/draft` })
  return applyDraft(store, res.data, options)
}

async function patchDraftMeta(store, patch) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return null
  const body = {}
  if (patch.mealType != null) body.meal_type = toWireMealType(patch.mealType)
  if (Object.prototype.hasOwnProperty.call(patch, 'mealDate')) body.service_date = patch.mealDate || null
  const res = await api.request({ path: `/households/${hid}/draft`, method: 'PATCH', data: body })
  return applyDraft(store, res.data)
}

async function setDraftDish(store, recipeId, selected) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return null
  const res = selected
    ? await api.request({ path: `/households/${hid}/draft/dishes/${recipeId}`, method: 'PUT', data: { selected: true } })
    : await api.request({ path: `/households/${hid}/draft/dishes/${recipeId}`, method: 'DELETE' })
  return applyDraft(store, res.data)
}

async function clearDraft(store) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return null
  const res = await api.request({ path: `/households/${hid}/draft/dishes`, method: 'DELETE' })
  return applyDraft(store, res.data)
}

async function randomizeDraft(store) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return null
  const res = await api.request({ path: `/households/${hid}/draft/random`, method: 'POST', data: {} })
  return applyDraft(store, res.data)
}

async function syncMeals(store, filter = {}) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid) return []
  const query = {}
  if (filter.status) query.status = filter.status
  if (filter.serviceDate) query.service_date = filter.serviceDate
  if (filter.fromDate) query.from_date = filter.fromDate
  if (filter.toDate) query.to_date = filter.toDate
  const items = await listPaginated(api, `/households/${hid}/meals`, query)
  const unfiltered = !filter.status && !filter.serviceDate && !filter.fromDate && !filter.toDate
  return upsertMeals(store, items, unfiltered)
}

async function fetchMeal(store, mealId) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid || !mealId) return null
  const res = await api.request({ path: `/households/${hid}/meals/${mealId}` })
  const mapped = upsertMeals(store, [res.data], false)
  return mapped[0] || null
}

async function updateMealDishes(store, mealId, revision, recipeIds) {
  const { api, hid } = await resolveKitchenContext(store)
  if (!api || !hid || !mealId) return null
  const res = await api.request({
    path: `/households/${hid}/meals/${mealId}/dishes`,
    method: 'PUT',
    data: { revision, recipe_ids: recipeIds }
  })
  const mapped = upsertMeals(store, [res.data], false)
  return mapped[0] || null
}

function adaptServerShopping(serverList, mealLabels = {}) {
  if (!serverList) return null
  const mapItem = it => ({
    ingredientId: String(it.ingredient_id),
    name: it.name || '',
    key: 'ing:' + String(it.ingredient_id),
    cat: it.shop_category || '其他',
    amt: it.display_amount || '',
    from: (it.source_dishes || []).join(' · '),
    sourceMealIds: (it.source_meal_ids || []).map(String),
    checkedMealIds: (it.checked_meal_ids || []).map(String),
    checkState: it.check_state || (it.checked ? 'all' : 'none'),
    partial: it.check_state === 'partial',
    pantry: Boolean(it.is_pantry),
    bought: Boolean(it.checked)
  })
  const groups = (serverList.groups || []).map(g => {
    const rows = (g.items || []).map(mapItem)
    return {
      name: g.category,
      rows,
      left: rows.filter(r => !r.bought).length
    }
  })
  const need = groups.reduce((all, g) => all.concat(g.rows), [])
  const pantry = (serverList.pantry_items || []).map(mapItem)
  const extras = (serverList.extras || []).map(ex => ({
    extraId: String(ex.id),
    mealId: String(ex.meal_id),
    mealLabel: mealLabels[String(ex.meal_id)] || '',
    name: ex.label || '',
    key: 'extra:' + String(ex.id),
    addedByName: ex.added_by_name || '',
    bought: Boolean(ex.checked)
  }))
  const total = Number(serverList.total) || (need.length + extras.length)
  const done = Number(serverList.done) || (need.filter(r => r.bought).length + extras.filter(r => r.bought).length)
  return {
    householdId: String(serverList.household_id || ''),
    householdName: serverList.household_name || '',
    meals: (serverList.meals || []).map(m => ({
      id: String(m.id),
      date: m.service_date || '',
      mealType: fromWireMealType(m.meal_type),
      status: m.status || 'pending',
      diners: Number(m.diners) || 4,
      dishCount: Number(m.dish_count) || 0
    })),
    diners: Number(serverList.diners) || 4,
    uniformDiners: serverList.uniform_diners !== false,
    pantryNames: Array.isArray(serverList.pantry_names) ? serverList.pantry_names.slice() : [],
    groups,
    need,
    pantry,
    extras,
    total,
    done,
    left: serverList.left != null ? Number(serverList.left) : Math.max(0, total - done)
  }
}

async function fetchShopping(store, mealIds = [], overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const cleanIds = [...new Set((mealIds || []).map(id => String(id || '').trim()).filter(Boolean))]
  const data = cleanIds.length ? { meal_ids: cleanIds.join(',') } : {}
  const res = await api.request({ path: `/households/${hid}/shopping`, data })
  if (res && res.data && Array.isArray(res.data.pantry_names)) {
    store.change(s => { s.pantry = res.data.pantry_names.slice() })
  }
  return res ? res.data : null
}

async function setDiners(store, mealIds, diners, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const cleanIds = [...new Set((mealIds || []).map(id => String(id || '').trim()).filter(Boolean))]
  let res
  if (!cleanIds.length) {
    res = await api.request({ path: `/households/${hid}/draft/diners`, method: 'PUT', data: { diners } })
  } else if (cleanIds.length === 1) {
    res = await api.request({ path: `/households/${hid}/meals/${cleanIds[0]}/diners`, method: 'PUT', data: { diners } })
  } else {
    res = await api.request({ path: `/households/${hid}/meals/diners`, method: 'PUT', data: { meal_ids: cleanIds, diners } })
  }
  store.change(s => {
    s.diners = diners
    cleanIds.forEach(id => {
      const arr = s.arrangements.find(a => a.id === id)
      if (arr) arr.diners = diners
    })
  })
  return res ? res.data : null
}

async function fetchPantry(store, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const res = await api.request({ path: `/households/${hid}/pantry` })
  const items = res && res.data && Array.isArray(res.data.items) ? res.data.items : []
  store.change(s => { s.pantry = items.slice() })
  return items
}

async function addPantry(store, name, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const res = await api.request({ path: `/households/${hid}/pantry`, method: 'PUT', data: { name } })
  const items = res && res.data && Array.isArray(res.data.items) ? res.data.items : []
  store.change(s => { s.pantry = items.slice() })
  return items
}

async function removePantry(store, name, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const res = await api.request({
    path: `/households/${hid}/pantry?name=${encodeURIComponent(name)}`,
    method: 'DELETE'
  })
  const items = res && res.data && Array.isArray(res.data.items) ? res.data.items : []
  store.change(s => { s.pantry = items.slice() })
  return items
}

async function setShoppingCheck(store, mealIds, ingredientId, checked, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const cleanIds = [...new Set((mealIds || []).map(id => String(id || '').trim()).filter(Boolean))]
  const res = await api.request({
    path: `/households/${hid}/shopping/checks`,
    method: 'PUT',
    data: { meal_ids: cleanIds, ingredient_id: String(ingredientId), checked: Boolean(checked) }
  })
  return res ? res.data : null
}

async function addShoppingExtra(store, mealId, label, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid || !mealId) return null
  const res = await api.request({
    path: `/households/${hid}/meals/${mealId}/extras`,
    method: 'POST',
    data: { label }
  })
  return res ? res.data : null
}

async function checkShoppingExtra(store, mealId, extraId, checked, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid || !mealId || !extraId) return null
  const res = await api.request({
    path: `/households/${hid}/meals/${mealId}/extras/${extraId}/check`,
    method: 'PUT',
    data: { checked: Boolean(checked) }
  })
  return res ? res.data : null
}

async function removeShoppingExtra(store, mealId, extraId, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid || !mealId || !extraId) return null
  await api.request({
    path: `/households/${hid}/meals/${mealId}/extras/${extraId}`,
    method: 'DELETE'
  })
  return true
}

async function createShoppingShare(store, mealIds = [], overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const cleanIds = [...new Set((mealIds || []).map(id => String(id || '').trim()).filter(Boolean))]
  const res = await api.request({
    path: `/households/${hid}/shopping-shares`,
    method: 'POST',
    data: cleanIds.length ? { meal_ids: cleanIds } : {}
  })
  return res ? res.data : null
}

async function fetchShoppingShare(token) {
  const ctx = getHouseholdContext()
  if (!ctx.api || !ctx.loggedIn || !token) return null
  const res = await ctx.api.request({ path: `/shopping-shares/${encodeURIComponent(token)}` })
  return res ? res.data : null
}

async function fetchStats(store, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid) return null
  const res = await api.request({ path: `/households/${hid}/stats` })
  if (res && res.data) {
    store.change(s => {
      s.cookCount = Number(res.data.cook_count) || 0
    })
  }
  return res ? res.data : null
}

async function createMealRecordShare(store, mealId, overrideHid = '') {
  const ctx = await resolveKitchenContext(store)
  const api = ctx.api
  const hid = overrideHid || ctx.hid
  if (!api || !hid || !mealId) return null
  const res = await api.request({
    path: `/households/${hid}/meals/${mealId}/shares`,
    method: 'POST',
    data: {}
  })
  return res ? res.data : null
}

async function fetchMealRecordShare(token) {
  const ctx = getHouseholdContext()
  if (!ctx.api || !ctx.loggedIn || !token) return null
  const res = await ctx.api.request({ path: `/meal-shares/${encodeURIComponent(token)}` })
  return res ? res.data : null
}

module.exports = {
  SHANGHAI_OFFSET_MS,
  MEAL_TYPE_TO_WIRE,
  WIRE_TO_MEAL_TYPE,
  shanghaiDate,
  toWireMealType,
  fromWireMealType,
  fromServerRecipe,
  toServerRecipePayload,
  upsertRecipes,
  applyDraft,
  mapMealToArrangement,
  upsertMeals,
  getHouseholdContext,
  resolveKitchenContext,
  listAll,
  syncRecipes,
  fetchRecipeDetail,
  syncDraft,
  patchDraftMeta,
  setDraftDish,
  clearDraft,
  randomizeDraft,
  syncMeals,
  fetchMeal,
  updateMealDishes,
  adaptServerShopping,
  fetchShopping,
  setDiners,
  fetchPantry,
  addPantry,
  removePantry,
  setShoppingCheck,
  addShoppingExtra,
  checkShoppingExtra,
  removeShoppingExtra,
  createShoppingShare,
  fetchShoppingShare,
  fetchStats,
  createMealRecordShare,
  fetchMealRecordShare
}
