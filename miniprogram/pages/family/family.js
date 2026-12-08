const store = require('../../model/store')
const kitchenApi = require('../../shared/kitchen-api')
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
      if (this.data.loggedIn && this.data.household) {
        const [stats, , pantry] = await Promise.all([
          kitchenApi.fetchStats(store).catch(() => null),
          kitchenApi.syncRecipes(store).catch(() => []),
          kitchenApi.fetchPantry(store).catch(() => null)
        ])
        const allRecipes = store.get().recipes.map(r => store.recipeView(r))
        const statByUser = new Map((stats && Array.isArray(stats.members) ? stats.members : []).map(m => [String(m.user_id), m]))
        const enrichedMembers = (this.data.members || []).map(member => {
          const uid = String(member.user_id)
          const ms = statByUser.get(uid)
          const recipes = allRecipes.filter(r => r.specialtyUserId ? String(r.specialtyUserId) === uid : r.who === member.display_name)
          return Object.assign({}, member, {
            madeCount: ms ? Number(ms.made_count) || 0 : recipes.reduce((sum, r) => sum + (Number(r.made) || 0), 0),
            recipeCount: ms ? Number(ms.specialty_count) || 0 : recipes.length,
            recipes
          })
        })
        const nextHousehold = pantry
          ? Object.assign({}, this.data.household, { pantry })
          : this.data.household
        this.setData({
          household: nextHousehold,
          members: enrichedMembers,
          cookCount: stats ? Number(stats.cook_count) || 0 : store.get().cookCount
        })
        return
      }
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
