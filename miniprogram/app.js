const { API_BASE_URL } = require('./config/secret.config')
const { createClient } = require('./shared/request')

App({
  onLaunch() {
    this.api = createClient(wx, API_BASE_URL)
    this.login().catch(error => wx.showToast({title: error.message, icon: 'none'}))
  },
  login() {
    if (!this.loggingIn) {
      this.loggingIn = new Promise((resolve, reject) => wx.login({
        success: result => result.code ? resolve(result.code) : reject(new Error('微信登录失败，请重试')),
        fail: () => reject(new Error('微信登录失败，请重试'))
      })).then(code => this.api.request({path: '/sessions', method: 'POST', auth: false, data: {code}}))
        .then(({data}) => {
          this.api.setSession(data)
          return data
        }).finally(() => { this.loggingIn = null })
    }
    return this.loggingIn
  }
})
