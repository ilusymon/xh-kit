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

function enrichMembers(rows, currentUserId) {
  const recipes = store.get().recipes
  return rows.map(row => {
    const specialty = recipes.filter(r => r.who === row.display_name && r.source === 'family')
    return {
      ...row,
      self: row.user_id === currentUserId,
      user: store.avatar(row.display_name),
      recipeCount: specialty.length,
      madeCount: specialty.reduce((sum, r) => sum + (r.made || 0), 0),
      recipes: specialty.map(r => store.recipeView(r))
    }
  })
}

async function refreshHousehold() {
  const serial = this.householdLoad = (this.householdLoad || 0) + 1
  const app = typeof getApp === 'function' ? getApp() : null
  const api = app && app.api
  if (!hasSession(api)) {
    applyScope(api, null)
    const guest = {loggedIn: false, ready: true, error: '', homes: [], household: null, members: [], me: '', user: null}
    if (app) app.account = guest
    this.setData({...guest, sheet: ''})
    return
  }
  this.setData({loggedIn: true, ready: false, error: '', household: null, members: [], me: '', user: null, sheet: ''})
  try {
    const {data: household} = await api.request({path: '/households/current'})
    const homes = await listAll(api, '/households')
    const rows = household ? await listAll(api, '/households/' + household.id + '/members') : []
    if (serial !== this.householdLoad) return
    applyScope(api, household)
    const id = api.getSession()?.user_id
    const members = enrichMembers(rows, id)
    const myself = members.find(row => row.self)
    const me = myself?.display_name || ''
    store.setAuthor(me)
    const snapshot = {
      loggedIn: true,
      ready: true,
      error: '',
      homes,
      household,
      members,
      me,
      user: myself?.user || null
    }
    if (app) app.account = snapshot
    this.setData(snapshot)
  } catch (error) {
    if (serial !== this.householdLoad) return
    if (error && error.code === 'UNAUTHENTICATED') {
      if (api && api.clearSession) api.clearSession()
      applyScope(api, null)
      const guest = {loggedIn: false, ready: true, error: '', homes: [], household: null, members: [], me: '', user: null}
      if (app) app.account = guest
      this.setData(guest)
      return
    }
    this.setData({loggedIn: true, ready: false, error: error.message})
  }
}
module.exports = {refreshHousehold, listAll, applyScope, hasSession, enrichMembers}
