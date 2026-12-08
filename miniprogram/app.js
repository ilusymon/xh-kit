const { API_BASE_URL } = require('./config/secret.config')
const { createClient } = require('./shared/request')
const store = require('./model/store')
const { applyScope, hasSession, listAll, enrichMembers, isHouseholdOwner } = require('./shared/household')

function guestAccount() {
  return { loggedIn: false, ready: true, error: '', homes: [], household: null, personalKitchen: null, isOwner: false, members: [], me: '', user: null }
}

App({
  onLaunch(options = {}) {
    this.launchInvite = options.path === 'pages/invite/invite' && options.query?.token
    this.api = createClient(wx, API_BASE_URL, () => this.login())
    this.account = guestAccount()
    this.lastOwner = this.api.getSession()?.user_id
    if (hasSession(this.api)) {
      applyScope(this.api, null)
      this.account = { ...guestAccount(), loggedIn: true, ready: false }
      this.ready = this.syncHousehold().catch(() => {})
    } else if (this.launchInvite) {
      store.setScope(store.GUEST_SCOPE)
      this.ready = this.login().catch(error => wx.showToast({ title: error.message, icon: 'none' }))
    } else {
      store.setScope(store.GUEST_SCOPE)
      this.ready = Promise.resolve()
    }
  },
  isLoggedIn() {
    return hasSession(this.api)
  },
  async syncHousehold() {
    if (!hasSession(this.api)) {
      applyScope(this.api, null)
      this.account = guestAccount()
      return null
    }
    try {
      const { data: household } = await this.api.request({ path: '/households/current' })
      const homes = await listAll(this.api, '/households')
      const rows = household ? await listAll(this.api, '/households/' + household.id + '/members') : []
      applyScope(this.api, household)
      const id = this.api.getSession()?.user_id
      const members = enrichMembers(rows, id, household?.owner_id)
      const isOwner = isHouseholdOwner(household, id, members)
      const myself = members.find(row => row.self)
      const me = myself?.display_name || ''
      store.setAuthor(me)
      const prevPersonal = this.account && this.account.personalKitchen && this.account.personalKitchen.ownerUserId === id
        ? this.account.personalKitchen
        : null
      this.account = {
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
      return household
    } catch (error) {
      if (error && error.code === 'UNAUTHENTICATED') {
        this.logout()
        return null
      }
      this.account = { ...guestAccount(), loggedIn: true, ready: false, error: error.message }
      throw error
    }
  },
  login() {
    if (!this.loggingIn) {
      this.loggingIn = new Promise((resolve, reject) => wx.login({
        success: result => result.code ? resolve(result.code) : reject(new Error('微信登录失败，请重试')),
        fail: () => reject(new Error('微信登录失败，请重试'))
      })).then(code => this.api.request({ path: '/sessions', method: 'POST', auth: false, data: { code } }))
        .then(async ({ data }) => {
          const changed = this.lastOwner && this.lastOwner !== data.user_id
          this.lastOwner = data.user_id
          this.api.setSession(data)
          applyScope(this.api, null)
          try {
            await this.syncHousehold()
          } catch (error) {}
          if (changed) {
            const pages = getCurrentPages()
            const top = pages[pages.length - 1]
            const invite = top ? top.route === 'pages/invite/invite' && top.options?.token : this.launchInvite
            wx.reLaunch({ url: invite ? '/pages/invite/invite?token=' + encodeURIComponent(invite) : '/pages/index/index' })
          }
          return data
        }).finally(() => { this.loggingIn = null })
    }
    return this.loggingIn
  },
  logout() {
    this.api.clearSession()
    this.account = guestAccount()
    store.setAuthor('')
    store.setScope(store.GUEST_SCOPE)
  }
})
