const { API_BASE_URL } = require('./config/secret.config')
const { createClient } = require('./shared/request')

App({
  onLaunch() {
    // 页面和后续登录流程通过 getApp().api 共用当前环境的业务客户端。
    this.api = createClient(wx, API_BASE_URL)
    require('./model/store').get()
  }
})
