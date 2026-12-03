Page({
  data: {invitation: null, error: ''},
  onLoad(query) {
    this.token = query.token
    this.load()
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
