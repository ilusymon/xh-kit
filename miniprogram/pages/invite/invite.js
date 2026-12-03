Page({
  data: {invitation: null, error: '', displayName: '', joining: false},
  onLoad(query) {
    this.token = query.token
    this.load()
  },
  inputName(event) { this.setData({displayName: event.detail.value}) },
  async join() {
    if (!this.data.invitation || this.data.joining) return
    const display_name = this.data.displayName.trim()
    if (!display_name) return wx.showToast({title: '请填写家庭称呼', icon: 'none'})
    this.setData({joining: true, error: ''})
    try {
      const api = getApp().api
      const {data} = await api.request({path: '/invites/join', method: 'POST', data: {token: this.token, display_name}})
      require('../../shared/household').applyScope(api, {id: data.household_id})
      wx.reLaunch({url: '/pages/family/family'})
    } catch (error) {
      this.setData({error: error.message, invitation: error.code === 'INVITE_INVALID' ? null : this.data.invitation})
    } finally { this.setData({joining: false}) }
  },
  async load() {
    this.setData({error: ''})
    if (!/^[A-Za-z0-9_-]{43}$/.test(this.token || '')) return this.setData({error: '邀请链接无效'})
    try {
      await getApp().ready
      const {data} = await getApp().api.request({path: '/invites/preview', method: 'POST', data: {token: this.token}})
      this.setData({invitation: data})
    } catch (error) { this.setData({invitation: null, error: error.message}) }
  }
})
