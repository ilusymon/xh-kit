const store = require('../model/store')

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
  store.setScope(api.cacheKey() + '.household.' + (household?.id || 'none'))
}
async function refreshHousehold() {
  const serial = this.householdLoad = (this.householdLoad || 0) + 1
  const api = getApp().api
  this.setData({ready: false, error: '', household: null, members: [], me: '', user: null, sheet: ''})
  try {
    const {data: household} = await api.request({path: '/households/current'})
    const homes = await listAll(api, '/households')
    const rows = household ? await listAll(api, '/households/' + household.id + '/members') : []
    if (serial !== this.householdLoad) return
    applyScope(api, household)
    const id = api.getSession().user_id
    const members = rows.map(row => ({...row, self: row.user_id === id, user: store.avatar(row.display_name)}))
    const myself = members.find(row => row.self)
    this.setData({ready: true, homes, household, members, me: myself?.display_name || '', user: myself?.user || null})
  } catch (error) {
    if (serial === this.householdLoad) this.setData({error: error.message})
  }
}
module.exports = {refreshHousehold, listAll, applyScope}
