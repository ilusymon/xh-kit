const { hasSession } = require('../../shared/household')

Page({
  data: {
    nav: { top: 48, height: 32, right: 104 },
    loggedIn: true,
    loggingIn: false,
    loading: true,
    invitation: null,
    error: '',
    displayName: '',
    joining: false
  },
  onLoad(query = {}) {
    this.token = query.token
    if (typeof wx !== 'undefined' && (wx.getWindowInfo || wx.getSystemInfoSync)) {
      const info = wx.getWindowInfo ? wx.getWindowInfo() : wx.getSystemInfoSync()
      const rect = wx.getMenuButtonBoundingClientRect ? wx.getMenuButtonBoundingClientRect() : null
      this.setData({
        nav: {
          top: rect && rect.height ? rect.top : (info.statusBarHeight || 20) + 4,
          height: rect && rect.height || 32,
          right: rect && rect.left ? info.windowWidth - rect.left + 8 : 104
        }
      })
    }
    this.load()
  },
  back() {
    if (typeof getCurrentPages === 'function' && getCurrentPages().length > 1) wx.navigateBack()
    else wx.switchTab({ url: '/pages/index/index' })
  },
  goHome() {
    if (typeof wx !== 'undefined' && wx.switchTab) wx.switchTab({ url: '/pages/index/index' })
    else wx.reLaunch({ url: '/pages/index/index' })
  },
  inputName(event) { this.setData({displayName: event.detail.value}) },
  async loginAndLoad() {
    if (this.data.loggingIn) return
    this.setData({ loggingIn: true })
    try {
      await getApp().login()
      this.setData({ loggingIn: false, loggedIn: true })
      await this.load()
    } catch (error) {
      this.setData({ loggingIn: false, error: error.message })
    }
  },
  async join() {
    if (!this.data.invitation || this.data.joining) return
    const display_name = this.data.displayName.trim()
    if (!display_name) return wx.showToast({title: '请填写家庭称呼', icon: 'none'})
    this.setData({joining: true, error: ''})
    try {
      const api = getApp().api
      const {data} = await api.request({path: '/invites/' + this.token + '/memberships', method: 'POST', data: {display_name}})
      require('../../shared/household').applyScope(api, {id: data.household_id})
      wx.reLaunch({url: '/pages/family/family'})
    } catch (error) {
      this.setData({error: error.message, invitation: error.code === 'INVITE_INVALID' ? null : this.data.invitation})
    } finally { this.setData({joining: false}) }
  },
  async load() {
    this.setData({error: '', loading: true})
    if (!/^[A-Za-z0-9_-]{43}$/.test(this.token || '')) {
      return this.setData({loading: false, error: '邀请链接无效'})
    }
    try {
      const app = getApp()
      await app.ready
      if (app.api && app.api.getSession && !hasSession(app.api)) {
        return this.setData({loading: false, loggedIn: false, invitation: null})
      }
      const {data} = await app.api.request({path: '/invites/' + this.token})
      this.setData({loading: false, loggedIn: true, invitation: data})
    } catch (error) {
      if (error && error.code === 'UNAUTHENTICATED') {
        return this.setData({loading: false, loggedIn: false, invitation: null, error: ''})
      }
      this.setData({loading: false, invitation: null, error: error.message})
    }
  }
})
