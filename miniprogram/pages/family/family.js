const store = require('../../model/store')
const page = require('../../shared/page')
const {toast} = page
const {refreshHousehold, exitHousehold} = require('../../shared/household')

Page(page('family', {
  initial: {household: null, isOwner: false, exitingHousehold: false, ready: false, familyName: '', displayName: '', cookCount: 0},
  methods: {
    ...require('../../shared/invite'),
    exitHousehold,
    async refresh() {
      await refreshHousehold.call(this)
      this.setData({cookCount: store.get().cookCount})
    },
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
      if (!this.ensureAuth()) return
      const name = this.data.familyName.trim(), display_name = this.data.displayName.trim()
      if (!name || !display_name) return toast('请填写家庭名和称呼')
      this.setData({saving: true})
      try {
        const {data} = await getApp().api.request({path: '/households', method: 'POST', data: {name, display_name}})
        this.setData({household: data, familyName: '', displayName: ''})
        await this.refresh()
        toast('创建好了')
      } catch (error) { toast(error.message) }
      finally { this.setData({saving: false}) }
    }
  }
}))
