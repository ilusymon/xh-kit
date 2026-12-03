const page = require('../../shared/page')
const {toast} = page
Page(page('family', {
  initial: {household: null, ready: false, familyName: '', displayName: ''},
  methods: {
    async refresh() {
      try {
        const {data} = await getApp().api.request({path: '/households/current'})
        this.setData({household: data, ready: true, error: ''})
      } catch (error) { this.setData({ready: false, error: error.message}) }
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
