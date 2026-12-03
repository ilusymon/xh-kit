const page = require('../../shared/page')
const {toast} = page
Page(page('family', {
  initial: {household: null, ready: false, familyName: '', displayName: ''},
  methods: {
    ...require('../../shared/invite'),
    refresh: require('../../shared/household').refreshHousehold,
    async switchHome(event) {
      const home = this.data.homes[Number(event.detail.value)]
      if (!home || home.id === this.data.household?.id || this.switching) return
      this.switching = true
      try {
        const api = getApp().api
        await api.request({path: '/households/' + home.id + '/selection', method: 'PUT'})
        require('../../shared/household').applyScope(api, home)
        wx.reLaunch({url: '/pages/family/family'})
      } catch (error) { toast(error.message) }
      finally { this.switching = false }
    },
    input(event) { this.setData({[event.currentTarget.dataset.field]: event.detail.value}) },
    async create() {
      if (this.data.saving) return
      const name = this.data.familyName.trim(), display_name = this.data.displayName.trim()
      if (!name || !display_name) return toast('请填写家庭名和称呼')
      this.setData({saving: true})
      try {
        const {data} = await getApp().api.request({path: '/households', method: 'POST', data: {name, display_name}})
        this.setData({household: data})
        await this.refresh()
      } catch (error) { toast(error.message) }
      finally { this.setData({saving: false}) }
    }
  }
}))
