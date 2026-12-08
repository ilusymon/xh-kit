const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const {
  dataOf,
  navigate,
  ask,
  toast,
  handleHouseholdError
} = require('../shared/page')
const candidates = entries => store.get().recipes.filter(recipe => !entries.some(entry => entry.id === recipe.id))
const preview = () => toast('当前为本地演示，不会真的发出去')
const activeArrangement = page => store.arrangement(page.query.id)

exports.confirm = {
  start() {
    this.userSelected = false
    this.confirmSub = null
    this.confirmKey = ''
  },
  async sync() {
    await Promise.all([
      kitchenApi.syncDraft(store, { keepSelection: Boolean(this.userSelected) }),
      kitchenApi.syncRecipes(store)
    ])
  },
  read(data) {
    const rows = store.dishes()
    return {
      rows,
      sum: store.summary(rows),
      mealType: data.mealType,
      mealDate: data.mealDate,
      days: [0, 1, 2].map(delta => store.offset(store.today(), delta)).map(date => ({
        date,
        label: store.dayText(date)
      }))
    }
  },
  methods: {
    invalidateConfirmSubmission() {
      this.confirmSub = null
      this.confirmKey = ''
    },
    date(event) {
      this.userSelected = true
      this.invalidateConfirmSubmission()
      store.change(data => {
        data.mealDate = dataOf(event).date
      })
      this.refresh()
    },
    addDish() {
      if (!this.ensureAuth(() => this.addDish())) return
      this.openPick(candidates(store.get().tonight), async id => {
        const { api, hid } = await kitchenApi.resolveKitchenContext(store)
        if (api && hid) {
          try {
            await kitchenApi.setDraftDish(store, id, true)
            this.invalidateConfirmSubmission()
            this.refresh()
            toast('加上了')
          } catch (error) {
            await handleHouseholdError(this, error)
            toast(error.details?.[0]?.issue || error.message)
          }
          return
        }
        store.change(data => store.toggle(data.tonight, id))
        this.refresh()
        toast('加上了')
      })
    },
    async submit() {
      if (this.submitting) return
      if (!this.ensureAuth(() => this.submit())) return
      const { api, hid, userId } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        this.submitting = true
        try {
          if (!store.get().draftId) {
            await kitchenApi.syncDraft(store, { keepSelection: true })
          }
          const current = store.get()
          if (!current.tonight.length) {
            this.refresh()
            return toast('请先向草稿添加菜谱')
          }
          const payload = {
            draft_id: String(current.draftId),
            revision: Number(current.draftRevision) || 1,
            service_date: current.mealDate,
            meal_type: kitchenApi.toWireMealType(current.mealType)
          }
          const snapKey = hid + ':' + userId + ':' + JSON.stringify(payload)
          if (!this.confirmSub || this.confirmKey !== snapKey) {
            this.confirmSub = api.createSubmission({
              path: `/households/${hid}/meals`,
              method: 'POST',
              data: payload
            })
            this.confirmKey = snapKey
          }
          const { data: createdMeal } = await this.confirmSub.send()
          kitchenApi.upsertMeals(store, [createdMeal], false)
          store.change(data => {
            data.tonight = []
            data.mealType = '晚餐'
            data.mealDate = store.today()
          })
          await kitchenApi.syncDraft(store).catch(() => {})
          this.userSelected = false
          this.invalidateConfirmSubmission()
          navigate('success', { id: String(createdMeal.id) }, true)
        } catch (error) {
          await handleHouseholdError(this, error)
          if (error && error.code === 'REVISION_CONFLICT') {
            this.userSelected = true
            this.invalidateConfirmSubmission()
            await kitchenApi.syncDraft(store, {
              draftId: store.get().draftId,
              keepSelection: true
            }).catch(() => {})
            this.refresh()
            return toast('草稿已被家人更新，请核对最新菜品后再确认')
          }
          if (error && error.code === 'EMPTY_DRAFT') {
            this.invalidateConfirmSubmission()
            await kitchenApi.syncDraft(store, { keepSelection: true }).catch(() => {})
            this.refresh()
            return toast(error.message || '请先向草稿添加菜谱')
          }
          toast(error.details?.[0]?.issue || error.message)
        } finally {
          this.submitting = false
        }
        return
      }
      const id = store.confirm()
      if (id) navigate('success', {
        id
      }, true)
    }
  }
}

exports.success = {
  async sync() {
    if (!this.query || !this.query.id) return
    try {
      await kitchenApi.fetchMeal(store, this.query.id)
    } catch (error) {
      if (error && error.code === 'RESOURCE_NOT_FOUND') {
        store.change(data => {
          data.arrangements = data.arrangements.filter(item => item.id !== this.query.id)
        })
        return
      }
      throw error
    }
  },
  read() {
    const arr = activeArrangement(this)
    return {
      arr: arr ? store.arrView(arr) : null
    }
  },
  methods: {
    list() {
      navigate('schedule', {}, true)
    }
  }
}

exports.schedule = {
  initial: {
    selected: []
  },
  async sync() {
    const meals = await kitchenApi.syncMeals(store)
    const validIds = new Set(meals.map(m => m.id))
    const pruned = (this.data.selected || []).filter(id => validIds.has(id))
    if (pruned.length !== (this.data.selected || []).length) {
      this.setData({ selected: pruned })
    }
  },
  read(data) {
    const selected = this.data.selected,
      dates = [...new Set(data.arrangements.map(arr => arr.date))].sort()
    return {
      groups: dates.map(date => {
        const meals = data.arrangements.filter(arr => arr.date === date).sort((left, right) => {
          const orderDiff = store.seed.enums.mealTypes.indexOf(left.mealType) - store.seed.enums.mealTypes.indexOf(right.mealType)
          if (orderDiff !== 0) return orderDiff
          return String(left.id).localeCompare(String(right.id))
        }).map(arr => Object.assign(store.arrView(arr), {
          on: selected.includes(arr.id)
        }))
        return {
          date,
          label: store.dayText(date),
          dateText: store.dateText(date),
          meals,
          all: meals.every(arr => arr.on),
          some: meals.some(arr => arr.on)
        }
      })
    }
  },
  methods: {
    select(event) {
      const {
        date,
        id
      } = dataOf(event)
      const group = date ? this.data.groups.find(item => item.date === date) : null
      const ids = date ? (group ? group.meals.map(arr => String(arr.id)) : []) : [String(id)]
      const list = this.data.selected
      this.setData({
        selected: ids.every(key => list.includes(key)) ? list.filter(key => !ids.includes(key)) : [...new Set(list.concat(ids))]
      })
      this.refresh()
    },
    shop() {
      navigate('shop', {
        arr: this.data.selected.join(',')
      })
    }
  }
}

exports.menu = {
  initial: {
    shareBlocked: '',
    recordHouseholdName: '',
    recordShareToken: ''
  },
  start(query) {
    this.sharedRecord = null
    this.shareBlocked = ''
    this.serverShop = null
    this.completeSub = null
    this.completeKey = ''
    this.recordShareToken = ''
    if (query && query.share && !kitchenApi.getHouseholdContext().loggedIn) {
      this.ensureAuth()
    }
  },
  async sync() {
    if (this.query && this.query.share) {
      try {
        const view = await kitchenApi.fetchMealRecordShare(this.query.share)
        if (view && view.meal) {
          this.shareBlocked = ''
          this.sharedRecord = {
            token: view.token || this.query.share,
            householdId: String(view.household_id || ''),
            householdName: view.household_name || '',
            cookCount: Number(view.cook_count) || 0,
            arr: kitchenApi.mapMealToArrangement(store, view.meal)
          }
          this.recordShareToken = view.token || this.query.share
        }
      } catch (error) {
        if (error && error.code === 'HOUSEHOLD_FORBIDDEN') {
          this.sharedRecord = null
          this.shareBlocked = '你不是这个家庭的成员，无法查看这份餐单'
          return
        }
        if (error && error.code === 'RESOURCE_NOT_FOUND') {
          this.sharedRecord = null
          this.shareBlocked = '这份餐后记录卡已失效或不存在'
          return
        }
        throw error
      }
      return
    }
    if (!this.query || !this.query.id) return
    try {
      const [meal, , shopList, stats] = await Promise.all([
        kitchenApi.fetchMeal(store, this.query.id),
        kitchenApi.syncRecipes(store),
        kitchenApi.fetchShopping(store, [this.query.id]).catch(() => null),
        kitchenApi.fetchStats(store).catch(() => null)
      ])
      this.serverShop = shopList
      if (stats && stats.household_name) {
        this.serverHouseholdName = stats.household_name
      }
      if (meal && meal.completed && !this.recordShareToken) {
        kitchenApi.createMealRecordShare(store, meal.id).then(sh => {
          if (sh && sh.token) {
            this.recordShareToken = sh.token
            this.setData({ recordShareToken: sh.token })
          }
        }).catch(() => {})
      }
    } catch (error) {
      if (error && error.code === 'RESOURCE_NOT_FOUND') {
        store.change(data => {
          data.arrangements = data.arrangements.filter(item => item.id !== this.query.id)
        })
        return
      }
      throw error
    }
  },
  read(data, ctx) {
    if (this.shareBlocked) {
      return {
        arr: null,
        shareBlocked: this.shareBlocked,
        shareMode: Boolean(this.query && this.query.share)
      }
    }
    const source = this.sharedRecord ? this.sharedRecord.arr : activeArrangement(this)
    if (!source) return {
      arr: null,
      shareBlocked: '',
      shareMode: Boolean(this.query && this.query.share)
    }
    const arr = store.arrView(source)
    const sh = this.serverShop ? kitchenApi.adaptServerShopping(this.serverShop) : store.shopping(arr.rows)
    const cookCount = this.sharedRecord ? this.sharedRecord.cookCount : data.cookCount
    const recordHouseholdName = (this.sharedRecord && this.sharedRecord.householdName) || this.serverHouseholdName || (ctx && ctx.familyLabel) || '我的小灶'
    return {
      arr,
      shareBlocked: '',
      shareMode: Boolean(this.sharedRecord),
      shareToken: (this.query && this.query.share) || '',
      selected: arr.rows.find(row => row.id === this.selectedId) || arr.rows[0] || null,
      sh,
      cookCount,
      recordHouseholdName,
      recordShareToken: this.recordShareToken || ''
    }
  },
  methods: {
    select(event) {
      this.selectedId = String(dataOf(event).id || '')
      this.refresh()
    },
    changeDish(event) {
      if (!this.ensureAuth(() => this.changeDish(event))) return
      const arr = activeArrangement(this),
        previous = dataOf(event).id ? String(dataOf(event).id) : ''
      if (!arr || arr.completed) return
      this.openPick(candidates(arr.dishIds), async id => {
        const pickedId = String(id)
        const { api, hid } = await kitchenApi.resolveKitchenContext(store)
        if (api && hid) {
          const nextIds = arr.dishIds.map(item => String(item.id))
          const index = previous ? nextIds.indexOf(previous) : -1
          if (index >= 0) nextIds.splice(index, 1, pickedId)
          else nextIds.push(pickedId)
          try {
            await kitchenApi.updateMealDishes(store, arr.id, Number(arr.revision) || 1, nextIds)
            this.completeSub = null
            this.completeKey = ''
            this.serverShop = await kitchenApi.fetchShopping(store, [arr.id]).catch(() => null)
            this.selectedId = pickedId
            this.refresh()
            toast(previous ? '换好了' : '加上了')
          } catch (error) {
            await handleHouseholdError(this, error)
            if (error && error.code === 'REVISION_CONFLICT') {
              await kitchenApi.fetchMeal(store, arr.id).catch(() => {})
              this.refresh()
              return toast('这份安排已被家人修改，已刷新最新菜单')
            }
            if (error && error.code === 'MEAL_COMPLETED') {
              await kitchenApi.fetchMeal(store, arr.id).catch(() => {})
              this.refresh()
              return toast(error.message || '该餐次已完成，不能再改菜')
            }
            toast(error.details?.[0]?.issue || error.message)
          }
          return
        }
        store.change(() => {
          const index = arr.dishIds.findIndex(item => item.id === previous)
          if (index >= 0) arr.dishIds.splice(index, 1, store.entry(pickedId))
          else arr.dishIds.push(store.entry(pickedId))
        })
        this.selectedId = pickedId
        this.refresh()
        toast(previous ? '换好了' : '加上了')
      }, previous ? '换一道菜' : '挑一道菜')
    },
    async openRecordCard() {
      const arr = this.data.arr
      if (!arr || !arr.completed) return
      if (!this.recordShareToken && !this.sharedRecord) {
        const sh = await kitchenApi.createMealRecordShare(store, arr.id).catch(() => null)
        if (sh && sh.token) {
          this.recordShareToken = sh.token
          if (sh.household_name) this.serverHouseholdName = sh.household_name
        }
      }
      this.refresh()
      this.setData({ sheet: 'record', recordShareToken: this.recordShareToken || '' })
    },
    finish() {
      if (!this.ensureAuth(() => this.finish())) return
      const arr = this.data.arr,
        left = this.data.sh ? this.data.sh.left : 0
      if (!arr) return
      if (arr.completed) return this.openRecordCard()
      ask(`${arr.mealType}这 ${arr.count} 道都做完了？`, `${arr.names}的「做过次数」都会 +1。` + (left ? `\n（这份的买菜清单还有 ${left} 样没勾）` : ''), '完成', async () => {
        if (this.completing) return
        const { api, hid, userId } = await kitchenApi.resolveKitchenContext(store)
        if (api && hid) {
          this.completing = true
          try {
            const payload = { revision: Number(arr.revision) || 1 }
            const snapKey = `${hid}:${userId}:${arr.id}:${payload.revision}`
            if (!this.completeSub || this.completeKey !== snapKey) {
              this.completeSub = api.createSubmission({
                path: `/households/${hid}/meals/${arr.id}/completion`,
                method: 'PUT',
                data: payload
              })
              this.completeKey = snapKey
            }
            const { data: result } = await this.completeSub.send()
            if (result && result.meal) {
              kitchenApi.upsertMeals(store, [result.meal], false)
            } else {
              await kitchenApi.fetchMeal(store, arr.id).catch(() => {})
            }
            store.change(d => {
              d.lastCompletedId = String(arr.id)
            })
            const [, stats, shareRes] = await Promise.all([
              kitchenApi.syncRecipes(store).catch(() => {}),
              kitchenApi.fetchStats(store).catch(() => null),
              kitchenApi.createMealRecordShare(store, arr.id).catch(() => null)
            ])
            if (stats && stats.household_name) this.serverHouseholdName = stats.household_name
            if (shareRes && shareRes.token) this.recordShareToken = shareRes.token
            this.completeSub = null
            this.completeKey = ''
            this.refresh()
            this.setData({
              sheet: 'record',
              recordShareToken: this.recordShareToken || ''
            })
          } catch (error) {
            await handleHouseholdError(this, error)
            if (error && error.code === 'REVISION_CONFLICT') {
              this.completeSub = null
              this.completeKey = ''
              await kitchenApi.fetchMeal(store, arr.id).catch(() => {})
              this.refresh()
              return toast('这份菜单已被家人更新，请核对后再完成')
            }
            toast(error.details?.[0]?.issue || error.message)
          } finally {
            this.completing = false
          }
          return
        }
        if (store.complete(arr.id)) {
          this.refresh()
          this.setData({
            sheet: 'record'
          })
        }
      })
    },
    closeRecord() {
      this.closeSheet()
      if (!this.sharedRecord) navigate('index')
    },
    publish() {
      this.closeSheet()
      navigate('publish', {
        arr: this.data.arr?.id || this.query.id,
        householdId: this.sharedRecord?.householdId,
        from: 'order'
      })
    },
    onShareAppMessage() {
      const arr = this.data.arr
      if (arr && arr.completed && this.recordShareToken) {
        return {
          title: `${arr.mealType}吃了${arr.names}`,
          path: '/pages/menu/menu?share=' + encodeURIComponent(this.recordShareToken),
          imageUrl: (arr.rows && arr.rows[0] && arr.rows[0].pic) || '/images/dishes/hsr.jpg'
        }
      }
      return {
        title: (this.data.recordHouseholdName || '星禾小灶') + '的今日餐单',
        path: arr ? '/pages/menu/menu?id=' + encodeURIComponent(arr.id) : '/pages/index/index'
      }
    },
    preview
  }
}

function buildMealLabels(meals) {
  const map = {}
  ;(meals || []).forEach(m => {
    const day = m.date ? store.dayText(m.date) : '草稿'
    map[String(m.id)] = m.date ? `${day} · ${m.mealType}` : `正在挑的${m.mealType}`
  })
  return map
}

exports.shop = {
  initial: {
    extra: '',
    showPantry: false,
    extraMealId: '',
    shareBlocked: '',
    shareInvalid: '',
    resolvedFromDraft: false,
    shareToken: ''
  },
  start(query) {
    this.serverList = null
    this.activeHid = ''
    this.shareBlocked = ''
    this.shareInvalid = ''
    this.resolvedFromDraft = false
    this.shareToken = ''
    if (query && query.share && !kitchenApi.getHouseholdContext().loggedIn) {
      this.ensureAuth()
    }
  },
  async sync() {
    if (this.query && this.query.share) {
      try {
        const view = await kitchenApi.fetchShoppingShare(this.query.share)
        this.shareBlocked = ''
        if (!view || !view.valid || !view.list) {
          this.serverList = null
          this.shareInvalid = (view && view.invalid_reason) || '这份采购清单已失效，请让家人重新分享'
          this.resolvedFromDraft = false
          return
        }
        this.shareInvalid = ''
        this.resolvedFromDraft = Boolean(view.resolved_from_draft)
        this.activeHid = String(view.household_id || '')
        this.serverList = view.list
        this.shareToken = view.token || this.query.share
        const mealIds = (view.list.meals || []).map(m => String(m.id))
        if (mealIds.length && !this.data.extraMealId) {
          this.setData({ extraMealId: mealIds[0] })
        }
        if (this.activeHid === kitchenApi.getHouseholdContext().hid) {
          await Promise.all(mealIds.map(id => kitchenApi.fetchMeal(store, id).catch(() => {})))
        }
      } catch (error) {
        if (error && error.code === 'HOUSEHOLD_FORBIDDEN') {
          this.serverList = null
          this.shareBlocked = '你不是这个家庭的成员，无法查看这份采购清单'
          return
        }
        if (error && error.code === 'RESOURCE_NOT_FOUND') {
          this.serverList = null
          this.shareInvalid = '这份采购清单已失效或不存在'
          return
        }
        throw error
      }
      return
    }
    const ids = [...new Set((this.query.arr || '').split(',').map(s => s.trim()).filter(Boolean))]
    const tasks = [kitchenApi.fetchShopping(store, ids)]
    if (ids.length) {
      ids.forEach(id => tasks.push(kitchenApi.fetchMeal(store, id).catch(() => {})))
    } else {
      tasks.push(kitchenApi.syncDraft(store).catch(() => {}))
      tasks.push(kitchenApi.syncRecipes(store).catch(() => {}))
    }
    const [list] = await Promise.all(tasks)
    if (list) {
      this.serverList = list
      this.activeHid = String(list.household_id || '')
      const mealIds = (list.meals || []).map(m => String(m.id))
      if (mealIds.length && (!this.data.extraMealId || !mealIds.includes(this.data.extraMealId))) {
        this.setData({ extraMealId: mealIds[0] })
      }
    }
  },
  read(data, ctx) {
    if (this.shareBlocked || this.shareInvalid) {
      return {
        rows: [],
        shareBlocked: this.shareBlocked,
        shareInvalid: this.shareInvalid,
        resolvedFromDraft: false,
        serverMode: Boolean(this.serverList)
      }
    }
    const queryIds = [...new Set((this.query.arr || '').split(',').map(s => s.trim()).filter(Boolean))]
    let sh
    let meals = []
    let rows = []
    let diners = data.diners
    let uniformDiners = true
    let familyLabel = (ctx && ctx.familyLabel) || '我的小灶'

    if (this.serverList) {
      const adaptedBase = kitchenApi.adaptServerShopping(this.serverList)
      meals = adaptedBase.meals
      const mealLabels = buildMealLabels(meals)
      sh = kitchenApi.adaptServerShopping(this.serverList, mealLabels)
      diners = sh.diners
      uniformDiners = sh.uniformDiners
      if (sh.householdName) familyLabel = sh.householdName
      const localArrs = meals.map(m => store.arrangement(m.id)).filter(Boolean)
      if (localArrs.length) {
        rows = localArrs.reduce((all, arr) => all.concat(store.dishes(arr)), [])
      } else if (meals.length === 1 && meals[0].status === 'draft') {
        rows = store.dishes()
      } else {
        // Shared view for another household: build lightweight dish summary placeholders from source dishes.
        const dishNames = [...new Set(sh.need.concat(sh.pantry).reduce((acc, it) => acc.concat(it.from ? it.from.split(' · ') : []), []).filter(Boolean))]
        rows = dishNames.map((name, idx) => ({ id: 's' + idx, name, initial: name.slice(0, 1), pic: '' }))
      }
    } else {
      const arrs = queryIds.map(store.arrangement).filter(Boolean)
      rows = queryIds.length ? arrs.reduce((all, arr) => all.concat(store.dishes(arr)), []) : store.dishes()
      sh = store.shopping(rows)
      sh.groups.forEach(group => {
        group.left = group.rows.filter(row => !row.bought).length
      })
      meals = arrs.map(a => ({ id: a.id, date: a.date, mealType: a.mealType, status: a.completed ? 'completed' : 'pending', diners: a.diners || data.diners, dishCount: a.dishIds.length }))
    }

    const mealOptions = meals.map(m => ({
      id: m.id,
      label: m.date ? `${store.dayText(m.date)} · ${m.mealType}` : `正在挑的${m.mealType}`
    }))
    const activeExtraMealId = (this.data.extraMealId && mealOptions.some(m => m.id === this.data.extraMealId))
      ? this.data.extraMealId
      : (mealOptions[0] ? mealOptions[0].id : '')
    const pending = sh.need.concat(sh.extras).filter(row => !row.bought)
    const hasContent = Boolean(rows.length || sh.total || sh.pantry.length || (meals.length && meals.some(m => m.dishCount > 0)))
    const dishCount = meals.length ? meals.reduce((sum, m) => sum + (m.dishCount || 0), 0) || rows.length : rows.length
    const dinersScopeNote = meals.length > 1
      ? (uniformDiners ? `调人数将同步应用到所选 ${meals.length} 餐` : `各餐人数不同，调整后将统一应用到所选 ${meals.length} 餐`)
      : ''

    return {
      sh,
      rows,
      hasContent,
      dishCount,
      meals,
      mealOptions,
      extraMealId: activeExtraMealId,
      diners,
      uniformDiners,
      dinersScopeNote,
      familyLabel,
      shareBlocked: '',
      shareInvalid: '',
      resolvedFromDraft: this.resolvedFromDraft,
      shareToken: this.shareToken || '',
      names: store.summary(rows).names,
      pending: pending.slice(0, 8),
      today: store.dateText(store.today()),
      shareTitle: pending.length ? '还要买 ' + pending.length + ' 样：' + pending.slice(0, 3).map(row => row.name).join('、') + (pending.length > 3 ? '…' : '') : '要买的都买齐了',
      source: meals.length > 1 ? `来自 ${meals.length} 餐` : (meals.length === 1 && meals[0].date) ? `${store.dayText(meals[0].date)} · ${meals[0].mealType}` : '正在挑的这一餐',
      returnLabel: this.query.share ? '回首页' : queryIds.length > 1 ? '回安排列表' : queryIds.length ? '回清单' : '继续点菜'
    }
  },
  methods: {
    targetMealIds() {
      if (this.serverList && Array.isArray(this.serverList.meals) && this.serverList.meals.length) {
        return this.serverList.meals.map(m => String(m.id))
      }
      const ids = [...new Set((this.query.arr || '').split(',').map(s => s.trim()).filter(Boolean))]
      if (ids.length) return ids
      const draftId = store.get().draftId
      return draftId ? [String(draftId)] : []
    },
    pickExtraMeal(event) {
      const id = String(dataOf(event).id || '')
      if (id) this.setData({ extraMealId: id })
    },
    async adjust(event) {
      if (!this.ensureAuth(() => this.adjust(event))) return
      const nextDiners = Math.min(12, Math.max(1, Number(this.data.diners || 4) + Number(dataOf(event).delta)))
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid) {
        try {
          const mealIds = this.targetMealIds()
          const isDraftOnly = this.serverList && this.serverList.meals && this.serverList.meals.length === 1 && this.serverList.meals[0].status === 'draft'
          const updated = await kitchenApi.setDiners(store, isDraftOnly ? [] : mealIds, nextDiners, targetHid)
          if (updated) this.serverList = updated
          this.refresh()
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.diners = nextDiners
      })
      this.refresh()
    },
    async check(event) {
      if (!this.ensureAuth(() => this.check(event))) return
      const { key, ingredientId, extraId, mealId, bought } = dataOf(event)
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid && (ingredientId || extraId)) {
        const targetChecked = !(bought === true || bought === 'true')
        try {
          if (extraId) {
            await kitchenApi.checkShoppingExtra(store, String(mealId), String(extraId), targetChecked, targetHid)
            const refreshed = await kitchenApi.fetchShopping(store, this.targetMealIds(), targetHid)
            if (refreshed) this.serverList = refreshed
          } else {
            const updated = await kitchenApi.setShoppingCheck(store, this.targetMealIds(), String(ingredientId), targetChecked, targetHid)
            if (updated) this.serverList = updated
          }
          this.refresh()
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.bought[key] = !data.bought[key]
      })
      this.refresh()
    },
    async pantry(event) {
      if (!this.ensureAuth(() => this.pantry(event))) return
      const { name } = dataOf(event)
      if (!name) return
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid) {
        try {
          const currentPantry = (this.serverList && Array.isArray(this.serverList.pantry_names))
            ? this.serverList.pantry_names
            : store.get().pantry
          if (currentPantry.includes(name)) {
            await kitchenApi.removePantry(store, name, targetHid)
            toast(name + ' 已移出常备')
          } else {
            await kitchenApi.addPantry(store, name, targetHid)
            toast(name + ' 已标为常备')
          }
          const refreshed = await kitchenApi.fetchShopping(store, this.targetMealIds(), targetHid)
          if (refreshed) this.serverList = refreshed
          this.refresh()
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.pantry = data.pantry.includes(name) ? data.pantry.filter(item => item !== name) : data.pantry.concat(name)
      })
      this.refresh()
    },
    expand() {
      this.setData({
        showPantry: !this.data.showPantry
      })
    },
    typeExtra(event) {
      this.setData({
        extra: event.detail.value
      })
    },
    async addExtra() {
      if (!this.ensureAuth(() => this.addExtra())) return
      const name = this.data.extra.trim()
      if (!name) return
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid) {
        const mealId = this.data.extraMealId || this.targetMealIds()[0]
        if (!mealId) return toast('请先选择要加入的餐次')
        try {
          await kitchenApi.addShoppingExtra(store, mealId, name, targetHid)
          const refreshed = await kitchenApi.fetchShopping(store, this.targetMealIds(), targetHid)
          if (refreshed) this.serverList = refreshed
          this.setData({ extra: '' })
          this.refresh()
          toast('加上了 ' + name)
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      if (this.data.sh.extras.concat(this.data.sh.need).some(row => row.name === name)) return toast('清单里已经有了')
      store.change(data => {
        data.extras.push(name)
      })
      this.setData({
        extra: ''
      })
      this.refresh()
      toast('加上了 ' + name)
    },
    async removeExtra(event) {
      if (!this.ensureAuth()) return
      const { name, extraId, mealId } = dataOf(event)
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid && extraId && mealId) {
        try {
          await kitchenApi.removeShoppingExtra(store, String(mealId), String(extraId), targetHid)
          const refreshed = await kitchenApi.fetchShopping(store, this.targetMealIds(), targetHid)
          if (refreshed) this.serverList = refreshed
          this.refresh()
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.extras = data.extras.filter(item => item !== name)
        delete data.bought['+' + name]
      })
      this.refresh()
    },
    returnTo() {
      if (this.query.share) return navigate('index')
      const arr = this.query.arr
      if (!arr) navigate('recipes')
      else {
        const page = arr.includes(',') ? 'schedule' : 'menu',
          stack = getCurrentPages(),
          previous = stack[stack.length - 2]
        if (previous && previous.route === 'pages/' + page + '/' + page && (page !== 'menu' || previous.options.id === arr)) wx.navigateBack()
        else navigate(page, {
          id: arr
        }, true)
      }
    },
    async share() {
      if (!this.ensureAuth(() => this.share())) return
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      const targetHid = this.activeHid || hid
      if (api && targetHid && !this.shareToken) {
        try {
          const mealIds = this.targetMealIds()
          const isDraftOnly = this.serverList && this.serverList.meals && this.serverList.meals.length === 1 && this.serverList.meals[0].status === 'draft'
          const created = await kitchenApi.createShoppingShare(store, isDraftOnly ? [] : mealIds, targetHid)
          if (created && created.token) {
            this.shareToken = created.token
          }
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
          return
        }
      }
      this.setData({
        sheet: 'share',
        shareToken: this.shareToken || ''
      })
    },
    send() {
      this.closeSheet()
      if (!this.shareToken) preview()
    },
    onShareAppMessage() {
      this.closeSheet()
      const path = this.shareToken
        ? '/pages/shop/shop?share=' + encodeURIComponent(this.shareToken)
        : '/pages/shop/shop' + (this.query.arr ? '?arr=' + encodeURIComponent(this.query.arr) : '')
      return {
        title: this.data.shareTitle || '买菜清单',
        path
      }
    }
  }
}
