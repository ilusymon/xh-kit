const { API_BASE_URL } = require('./config/secret.config')
const { createClient } = require('./shared/request')

App({
  onLaunch(options = {}) {
    this.launchInvite = options.path === 'pages/invite/invite' && options.query?.token
    this.api = createClient(wx, API_BASE_URL, () => this.login())
    this.lastOwner = this.api.getSession()?.user_id
    this.api.clearSession()
    this.ready = this.login().then(() => this.api.request({path: '/households/current'}))
      .then(({data}) => require('./shared/household').applyScope(this.api, data))
      .catch(error => wx.showToast({title: error.message, icon: 'none'}))
  },
  login() {
    if (!this.loggingIn) {
      this.loggingIn = new Promise((resolve, reject) => wx.login({
        success: result => result.code ? resolve(result.code) : reject(new Error('微信登录失败，请重试')),
        fail: () => reject(new Error('微信登录失败，请重试'))
      })).then(code => this.api.request({path: '/sessions', method: 'POST', auth: false, data: {code}}))
        .then(({data}) => {
          const changed = this.lastOwner && this.lastOwner !== data.user_id
          this.lastOwner = data.user_id
          this.api.setSession(data)
          if (changed) require('./model/store').setScope(this.api.cacheKey() + '.household.none')
          if (changed) {
            const pages = getCurrentPages()
            const top = pages[pages.length - 1]
            const invite = top ? top.route === 'pages/invite/invite' && top.options?.token : this.launchInvite
            wx.reLaunch({url: invite ? '/pages/invite/invite?token=' + encodeURIComponent(invite) : '/pages/index/index'})
          }
          return data
        }).finally(() => { this.loggingIn = null })
    }
    return this.loggingIn
  }
})
