const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const {
  dataOf,
  navigate,
  toast,
  accountContext,
  handleHouseholdError
} = require('../shared/page')
const view = recipe => store.recipeView(recipe)

exports.index = {
  async sync() {
    const [, , , draftShop] = await Promise.all([
      kitchenApi.syncRecipes(store),
      kitchenApi.syncDraft(store),
      kitchenApi.syncMeals(store),
      kitchenApi.fetchShopping(store).catch(() => null),
      kitchenApi.fetchPantry(store).catch(() => null)
    ])
    this.serverDraftShop = draftShop
  },
  read(data, ctx = accountContext()) {
    const rows = store.dishes(),
      day = store.today()
    const recipes = data.recipes.map(view)
    const recent = store.arrangement(data.lastCompletedId)
    const hasRecipes = recipes.length > 0
    const hasArrangements = data.arrangements.length > 0
    const sh = (this.serverDraftShop && rows.length && this.serverDraftShop.meals && this.serverDraftShop.meals[0] && Number(this.serverDraftShop.meals[0].dish_count) === rows.length)
      ? kitchenApi.adaptServerShopping(this.serverDraftShop)
      : store.shopping(rows)
    return {
      family: ctx.familyTitle,
      day: store.dateText(day),
      week: store.weekday(day),
      todayMeals: data.arrangements.filter(arr => arr.completed && arr.date === day).sort((a, b) => store.seed.enums.mealTypes.indexOf(a.mealType) - store.seed.enums.mealTypes.indexOf(b.mealType)).map(store.arrView),
      hasArrangements,
      last: recent && recent.completedAt === day ? store.arrView(recent) : null,
      mealType: data.mealType,
      hasRecipes,
      rows,
      sum: store.summary(rows),
      sh,
      veg: rows.length && !rows.some(row => row.cat === '素菜') ? recipes.filter(row => row.cat === '素菜' && !row.selected).sort((a, b) => a.mins - b.mins)[0] || null : null,
      quick: recipes.filter(row => !row.selected && row.mins <= 20).sort((a, b) => b.made - a.made),
      old: recipes.filter(row => row.last && row.source === 'family').sort((a, b) => b.ages - a.ages).slice(0, 3)
    }
  },
  methods: {
    async random() {
      if (this.randomizing) return
      if (!this.ensureAuth(() => this.random())) return
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        this.randomizing = true
        try {
          if (!store.get().recipes.length) {
            await kitchenApi.syncRecipes(store)
          }
          if (!store.get().recipes.length) {
            this.refresh()
            return toast('家里还没有菜谱，先去录一道或去「发现」看看')
          }
          await kitchenApi.randomizeDraft(store)
          this.serverDraftShop = await kitchenApi.fetchShopping(store).catch(() => null)
          this.refresh()
          const count = store.get().tonight.length
          toast(count ? ('来了 ' + count + ' 道') : '家里还没有菜谱，先去录一道或去「发现」看看')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        } finally {
          this.randomizing = false
        }
        return
      }
      if (!store.get().recipes.length) return toast('家里还没有菜谱，先去录一道或去「发现」看看')
      let count = 0
      store.change(data => {
        const pool = data.recipes.slice(),
          chosen = [];
        ['荤菜', '素菜', '汤'].forEach(cat => {
          const candidates = pool.filter(recipe => recipe.cat === cat && !chosen.includes(recipe))
          if (candidates.length) chosen.push(candidates[Math.floor(Math.random() * candidates.length)])
        })
        while (chosen.length < Math.min(3, pool.length)) {
          const remaining = pool.filter(row => !chosen.includes(row))
          chosen.push(remaining[Math.floor(Math.random() * remaining.length)])
        }
        count = chosen.length
        data.tonight = chosen.map(row => store.entry(row.id))
      })
      this.refresh()
      toast('来了 ' + count + ' 道')
    },
    async clear() {
      if (!this.ensureAuth(() => this.clear())) return
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        try {
          await kitchenApi.clearDraft(store)
          this.serverDraftShop = null
          this.refresh()
          toast('清空了')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.tonight = []
      })
      this.refresh()
      toast('清空了')
    },
    hideLast() {
      store.change(data => {
        data.lastCompletedId = null
      })
      this.refresh()
    }
  }
}

exports.recipes = {
  initial: {
    q: '',
    active: 0,
    anchor: ''
  },
  async sync() {
    const q = (this.data.q || '').trim()
    const tasks = [
      kitchenApi.syncRecipes(store),
      kitchenApi.syncDraft(store)
    ]
    if (q) {
      tasks.push(kitchenApi.syncRecipes(store, { q }).then(items => {
        this.remoteSearchQuery = q
        this.remoteHits = items.map(r => r.id)
      }))
    } else {
      this.remoteSearchQuery = ''
      this.remoteHits = null
    }
    await Promise.all(tasks)
  },
  read(data) {
    const recipes = data.recipes.map(view),
      q = this.data.q.trim(),
      rows = store.dishes()
    const sections = store.seed.enums.cats.map(cat => {
      const list = recipes.filter(row => row.cat === cat)
      return {
        cat,
        list,
        avg: list.length ? Math.round(store.summary(list).total / list.length) : 0,
        selected: list.filter(row => row.selected).length
      }
    }).filter(group => group.list.length)

    let hits = []
    if (q) {
      if (this.remoteSearchQuery === q && Array.isArray(this.remoteHits)) {
        const hitSet = new Set(this.remoteHits)
        hits = recipes.filter(row => hitSet.has(row.id))
      } else {
        hits = recipes.filter(row => (row.name + row.who + row.ingredientText).includes(q))
      }
    }
    return {
      sections,
      thumbs: rows.slice(0, 4),
      count: recipes.length,
      hits,
      sum: store.summary(rows),
      mealType: data.mealType
    }
  },
  methods: {
    async search(event) {
      const value = event.detail.value
      const q = value.trim()
      if (!q) {
        this.remoteSearchQuery = ''
        this.remoteHits = null
      }
      this.setData({
        q: value,
        active: 0,
        anchor: ''
      })
      this.refresh()
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid && q) {
        const seq = this.searchSeq = (this.searchSeq || 0) + 1
        try {
          const items = await kitchenApi.syncRecipes(store, { q })
          if (seq === this.searchSeq && this.data.q.trim() === q) {
            this.remoteSearchQuery = q
            this.remoteHits = items.map(r => r.id)
            this.refresh()
          }
        } catch (error) {
          await handleHouseholdError(this, error)
        }
      }
    },
    clearSearch() {
      this.search({
        detail: {
          value: ''
        }
      })
    },
    jump(event) {
      const active = Number(dataOf(event).index)
      this.lockUntil = Date.now() + 300
      this.setData({
        anchor: '',
        active
      }, () => this.setData({
        anchor: 'cat' + active
      }))
    },
    scroll() {
      if (Date.now() < (this.lockUntil || 0) || this.measuring) return
      this.measuring = true
      const query = wx.createSelectorQuery().in(this)
      query.select('#catalog').boundingClientRect()
      query.selectAll('.secGroup').boundingClientRect()
      query.exec(([box, groups]) => {
        this.measuring = false
        if (!box || !groups || Date.now() < (this.lockUntil || 0)) return
        let active = 0
        groups.forEach((group, index) => {
          if (group.top <= box.top + 8) active = index
        })
        if (active !== this.data.active) this.setData({
          active
        })
      })
    },
    arrange() {
      if (!this.data.sum.count) return toast('先点几道菜吧')
      if (!this.ensureAuth(() => navigate('confirm'))) return
      navigate('confirm')
    }
  }
}

exports.recipe = {
  start() {
    this.notFound = false
    this.sharedSnapshotDish = null
    this.setData({
      people: store.get().diners
    })
  },
  async sync() {
    const id = this.query && this.query.id
    if (!id) return
    if (this.query.share) {
      try {
        const view = await kitchenApi.fetchMealRecordShare(this.query.share)
        if (view && view.meal) {
          const arr = kitchenApi.mapMealToArrangement(store, view.meal)
          const dish = arr && arr.snapshot ? arr.snapshot.find(row => row.id === String(id)) : null
          if (dish) {
            this.sharedSnapshotDish = dish
            this.notFound = false
            return
          }
        }
      } catch (error) {
        if (error && (error.code === 'HOUSEHOLD_FORBIDDEN' || error.code === 'RESOURCE_NOT_FOUND')) {
          this.sharedSnapshotDish = null
          this.notFound = true
          return
        }
        throw error
      }
    }
    if (this.query.arr) {
      const existingArr = store.arrangement(this.query.arr)
      if (!existingArr || (existingArr.completed && !existingArr.snapshot)) {
        await kitchenApi.fetchMeal(store, this.query.arr).catch(() => {})
      }
      const arr = store.arrangement(this.query.arr)
      if (arr && arr.completed && arr.snapshot) {
        this.notFound = false
        return
      }
    }
    try {
      await Promise.all([
        kitchenApi.fetchRecipeDetail(store, id),
        kitchenApi.syncDraft(store)
      ])
      this.notFound = false
    } catch (error) {
      if (error && (error.code === 'RESOURCE_NOT_FOUND' || error.code === 'HOUSEHOLD_FORBIDDEN')) {
        this.notFound = true
        if (error.code === 'RESOURCE_NOT_FOUND') {
          store.removeRecipe(id)
        }
        this.refresh()
        return
      }
      throw error
    }
  },
  read(data) {
    if (this.notFound) {
      return {
        historical: false,
        r: null,
        post: null
      }
    }
    if (this.sharedSnapshotDish) {
      return {
        historical: true,
        r: store.recipeView(this.sharedSnapshotDish, this.data.people),
        post: null
      }
    }
    const live = store.byId(this.query.id),
      arr = store.arrangement(this.query.arr),
      historical = !!(arr && arr.completed && arr.snapshot),
      dish = historical ? arr.snapshot.find(row => row.id === this.query.id) : live
    const post = data.posts.find(item => item.savedAs === this.query.id)
    return {
      historical,
      r: store.recipeView(dish, this.data.people),
      post: post ? {
        id: post.id,
        title: post.title
      } : null
    }
  },
  methods: {
    adjust(event) {
      this.setData({
        people: Math.max(1, Math.min(12, this.data.people + Number(dataOf(event).delta)))
      })
      this.refresh()
    },
    async favorite() {
      if (!this.ensureAuth(() => this.favorite())) return
      const dish = store.byId(this.query.id)
      if (!dish) return
      const targetFav = !dish.fav
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        if (this.favoriting) return
        this.favoriting = true
        try {
          await api.request({
            path: `/households/${hid}/recipes/${dish.id}/favorite`,
            method: 'PUT',
            data: { favorited: targetFav }
          })
          store.change(() => {
            dish.fav = targetFav
          })
          this.refresh()
          toast(targetFav ? '收藏了，在「我的 · 收藏」里' : '已取消收藏')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        } finally {
          this.favoriting = false
        }
        return
      }
      store.change(() => {
        dish.fav = targetFav
      })
      this.refresh()
      toast(dish.fav ? '收藏了，在「我的 · 收藏」里' : '已取消收藏')
    }
  }
}
