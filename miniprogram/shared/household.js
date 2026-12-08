const store = require('../model/store')

function hasSession(api) {
  const session = api && api.getSession && api.getSession()
  if (!session || (!session.access_token && !session.user_id)) return false
  if (session.expires_at && Date.parse(session.expires_at) <= Date.now()) {
    if (api.clearSession) api.clearSession()
    return false
  }
  return true
}

async function listAll(api, path) {
  const items = []
  let cursor
  do {
    const {data} = await api.request({path, data: cursor ? {cursor} : {}})
    items.push(...data.items)
    cursor = data.next_cursor
  } while (cursor)
  return items
}

function applyScope(api, household) {
  if (!hasSession(api)) {
    store.setAuthor('')
    store.setScope(store.GUEST_SCOPE)
    return
  }
  store.setScope(api.cacheKey() + '.household.' + (household?.id || 'none'))
}

function enrichMembers(rows, currentUserId, ownerId) {
  const recipes = store.get().recipes
  return rows.map(row => {
    const specialty = recipes.filter(r => r.who === row.display_name && r.source === 'family')
    return {
      ...row,
      self: row.user_id === currentUserId,
      owner: Boolean(row.is_owner || (ownerId && row.user_id === ownerId)),
      user: store.avatar(row.display_name),
      recipeCount: specialty.length,
      madeCount: specialty.reduce((sum, r) => sum + (r.made || 0), 0),
      recipes: specialty.map(r => store.recipeView(r))
    }
  })
}

function isHouseholdOwner(household, userId, members = []) {
  if (!household || !userId) return false
  if (household.owner_id) return household.owner_id === userId
  return Array.isArray(members) && members.some(row => row.user_id === userId && (row.owner || row.is_owner))
}

async function refreshHousehold(details) {
  const serial = this.householdLoad = (this.householdLoad || 0) + 1
  const app = typeof getApp === 'function' ? getApp() : null
  const api = app && app.api
  if (!hasSession(api)) {
    this.householdScope = null
    applyScope(api, null)
    const guest = {loggedIn: false, ready: true, error: '', homes: [], household: null, isOwner: false, members: [], me: '', user: null}
    if (app) app.account = guest
    this.setData({...guest, sheet: ''})
    return
  }
  const keepContent = this.householdScope === store.getScope()
  if (!keepContent) {
    this.setData({loggedIn: true, ready: false, error: '', household: null, isOwner: false, members: [], me: '', user: null, sheet: ''})
  }
  try {
    const {data: household} = await api.request({path: '/households/current'})
    const homes = await listAll(api, '/households')
    const rows = household ? await listAll(api, '/households/' + household.id + '/members') : []
    if (serial !== this.householdLoad) return
    applyScope(api, household)
    const id = api.getSession()?.user_id
    const members = enrichMembers(rows, id, household?.owner_id)
    const isOwner = isHouseholdOwner(household, id, members)
    const myself = members.find(row => row.self)
    const me = myself?.display_name || ''
    store.setAuthor(me)
    const prevPersonal = app && app.account && app.account.personalKitchen && app.account.personalKitchen.ownerUserId === id
      ? app.account.personalKitchen
      : null
    const snapshot = {
      loggedIn: true,
      ready: true,
      error: '',
      homes,
      household,
      personalKitchen: prevPersonal,
      isOwner,
      members,
      me,
      user: myself?.user || null
    }
    if (app) app.account = snapshot
    const scope = store.getScope()
    const extra = details ? await details(snapshot) : {}
    if (serial !== this.householdLoad || scope !== store.getScope()) return
    this.householdScope = scope
    this.setData({...snapshot, ...extra})
  } catch (error) {
    if (serial !== this.householdLoad) return
    if (error && error.code === 'UNAUTHENTICATED') {
      if (api && api.clearSession) api.clearSession()
      this.householdScope = null
      applyScope(api, null)
      const guest = {loggedIn: false, ready: true, error: '', homes: [], household: null, isOwner: false, members: [], me: '', user: null}
      if (app) app.account = guest
      this.setData(guest)
      return
    }
    if (keepContent && this.householdScope === store.getScope() && error.code !== 'HOUSEHOLD_FORBIDDEN') {
      wx.showToast({title: error.message || '刷新失败', icon: 'none'})
      return
    }
    this.householdScope = null
    this.setData({loggedIn: true, ready: false, error: error.message, household: null, members: [], isOwner: false})
  }
}

function exitHousehold() {
  const home = this.data && this.data.household
  if (!home || this.exitingHousehold) return
  const {ask, toast} = require('./page')
  const app = typeof getApp === 'function' ? getApp() : null
  const api = app && app.api
  const userId = api && api.getSession && api.getSession()?.user_id
  const owner = Boolean(this.data.isOwner || isHouseholdOwner(home, userId, this.data.members))
  const title = owner ? `解散「${home.name}」？` : `退出「${home.name}」？`
  const content = owner
    ? '解散后所有成员都会移出该家庭，已发出的邀请码立即失效。'
    : '退出后将不再查看该家庭的菜谱和安排，如需回来可让家人重新邀请。'
  const confirmText = owner ? '解散家庭' : '退出家庭'
  ask(title, content, confirmText, async () => {
    if (this.exitingHousehold) return
    this.exitingHousehold = true
    this.setData({exitingHousehold: true})
    try {
      const path = owner
        ? '/households/' + home.id
        : '/households/' + home.id + '/members/current'
      await api.request({path, method: 'DELETE'})
      if (api && typeof api.cacheKey === 'function' && typeof wx !== 'undefined' && wx.removeStorageSync) {
        wx.removeStorageSync(api.cacheKey() + '.household.' + home.id)
      }
      if (app && typeof app.syncHousehold === 'function') {
        await app.syncHousehold()
      }
      if (typeof this.refresh === 'function') {
        await this.refresh()
      }
      toast(owner ? '已解散家庭' : '已退出家庭')
    } catch (error) {
      if (error && error.code === 'HOUSEHOLD_FORBIDDEN') {
        if (app && typeof app.syncHousehold === 'function') {
          await app.syncHousehold().catch(() => {})
        }
        if (typeof this.refresh === 'function') {
          await this.refresh()
        }
      }
      toast((error && error.message) || '操作失败，请稍后重试')
    } finally {
      this.exitingHousehold = false
      this.setData({exitingHousehold: false})
    }
  })
}

module.exports = {refreshHousehold, exitHousehold, isHouseholdOwner, listAll, applyScope, hasSession, enrichMembers}
