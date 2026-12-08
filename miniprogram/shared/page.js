const store = require('../model/store')
const { hasSession } = require('./household')
const kitchenApi = require('./kitchen-api')
const tabs = ['index', 'recipes', 'discover', 'me']
const authPages = ['edit', 'publish', 'confirm', 'schedule', 'menu', 'favs', 'family']
const url = (page, params = {}) => '/pages/' + page + '/' + page + Object.keys(params).filter(key => params[key] != null && params[key] !== '').map((key, index) => (index ? '&' : '?') + key + '=' + encodeURIComponent(params[key])).join('')
const toast = title => wx.showToast({
  title,
  icon: 'none'
})
const ask = (title, content, confirmText, action) => wx.showModal({
  title,
  content,
  confirmText,
  confirmColor: '#C9430E',
  success: result => {
    if (result.confirm) action()
  }
})
const dataOf = event => event.currentTarget.dataset
const photos = [...new Set(store.seed.recipes.concat(store.seed.discoverRecipes).map(recipe => recipe.img).filter(Boolean))]

function extractInviteToken(raw) {
  const value = String(raw || '').trim()
  const match = value.match(/[?&]token=([A-Za-z0-9_-]{43})/)
  if (match) return match[1]
  return value
}

function accountContext() {
  const app = typeof getApp === 'function' ? getApp() : null
  const loggedIn = hasSession(app && app.api)
  const userId = (loggedIn && app && app.api && app.api.getSession && app.api.getSession()?.user_id) || ''
  const household = loggedIn && app && app.account ? app.account.household : null
  const isOwner = Boolean(loggedIn && app && app.account && app.account.isOwner)
  const data = store.get()
  const me = loggedIn ? store.actor() : ''
  const familyTitle = !loggedIn ? store.seed.app.name : household ? household.name : (app && app.account && app.account.me ? app.account.me + '的小灶' : (data.demo ? store.seed.app.familyName : '我的小灶'))
  const familyLabel = household ? household.name : (data.demo ? store.seed.app.family : '我的小灶')
  return { loggedIn, userId: String(userId || ''), household, isOwner, me: me || '我', familyTitle, familyLabel }
}

function pickEmptyMessage(hasRecipes, filter) {
  if (!hasRecipes) return '家里还没有菜谱，先去录一道吧'
  if (filter && filter.trim()) return '没找到匹配的菜'
  return '家里的菜都选上了'
}

function navigate(page, params, replace) {
  if (tabs.includes(page)) return wx.switchTab({
    url: url(page)
  });
  wx[replace ? 'redirectTo' : 'navigateTo']({
    url: url(page, params)
  })
}

async function handleHouseholdError(page, error) {
  const app = typeof getApp === 'function' ? getApp() : null
  if (error && error.code === 'HOUSEHOLD_FORBIDDEN' && app && typeof app.syncHousehold === 'function') {
    await app.syncHousehold().catch(() => {})
    page.refresh()
  }
}

module.exports = function(name, options) {
  return Object.assign({
    data: Object.assign({
      nav: {
        top: 48,
        height: 32,
        right: 104
      },
      enums: store.seed.enums,
      legend: Object.keys(store.colors).map(label => ({
        label,
        color: store.colors[label][0]
      })),
      loggedIn: false,
      pageLoading: true,
      pageError: '',
      loggingIn: false,
      userId: '',
      hasHousehold: false,
      me: '我',
      familyTitle: store.seed.app.name,
      familyLabel: '我的小灶',
      sheet: '',
      inviteCode: '',
      filter: '',
      pickHasRecipes: false,
      pickEmptyText: '',
      photoOptions: photos.map(key => ({
        key,
        pic: store.image(key)
      }))
    }, options.initial || {}),
    onLoad(query) {
      this.query = {};
      Object.keys(query || {}).forEach(key => {
        try {
          this.query[key] = decodeURIComponent(query[key])
        } catch (error) {
          this.query[key] = query[key]
        }
      });
      const info = wx.getWindowInfo ? wx.getWindowInfo() : wx.getSystemInfoSync();
      const rect = wx.getMenuButtonBoundingClientRect();
      this.setData({
        nav: {
          top: rect && rect.height ? rect.top : (info.statusBarHeight || 20) + 4,
          height: rect && rect.height || 32,
          right: rect && rect.left ? info.windowWidth - rect.left + 8 : 104
        }
      });
    },
    onShow() {
      return this.loadPage()
    },
    async loadPage() {
      const scope = store.getScope()
      if (this.requestScope === scope) return
      this.requestScope = scope
      const seq = this.loadSeq = (this.loadSeq || 0) + 1
      const first = this.data.pageLoading || this.data.pageError || this.renderedScope !== scope
      if (first) this.setData({pageLoading: true, pageError: ''})
      try {
        if (!this.started) {
          await getApp().ready
          if (seq !== this.loadSeq) return
          this.requestScope = store.getScope()
          if (options.start) options.start.call(this, this.query)
          this.started = true
        }
        if (options.sync && hasSession(getApp().api)) {
          const error = await this.syncRemote()
          if (error) throw error
        } else {
          await this.refresh()
        }
        if (seq !== this.loadSeq) return
        this.renderedScope = store.getScope()
        if (first) this.setData({pageLoading: false, pageError: ''})
      } catch (error) {
        if (seq !== this.loadSeq) return
        const message = error.message || '加载失败，请重试'
        if (first) this.setData({pageLoading: false, pageError: message})
        else toast(message)
      } finally {
        if (seq === this.loadSeq) this.requestScope = null
      }
    },
    onUnload() {
      this.loadSeq = (this.loadSeq || 0) + 1
      this.syncSeq = (this.syncSeq || 0) + 1
      this.householdLoad = (this.householdLoad || 0) + 1
    },
    async syncRemote() {
      if (!options.sync) return
      const ctx = accountContext()
      if (!ctx.loggedIn) return
      const seq = this.syncSeq = (this.syncSeq || 0) + 1
      try {
        await options.sync.call(this, ctx)
        if (seq === this.syncSeq) this.refresh()
      } catch (error) {
        await handleHouseholdError(this, error)
        if (seq === this.syncSeq && options.onSyncError) {
          options.onSyncError.call(this, error)
        }
        return error
      }
    },
    refresh() {
      const ctx = accountContext()
      this.setData(Object.assign({
        loggedIn: ctx.loggedIn,
        userId: ctx.userId,
        hasHousehold: Boolean(ctx.household),
        me: ctx.me,
        familyTitle: ctx.familyTitle,
        familyLabel: ctx.familyLabel
      }, options.read ? (options.read.call(this, store.get(), ctx) || {}) : {}))
    },
    ensureAuth(afterLogin) {
      if (hasSession(getApp()?.api)) return true
      this.afterLogin = typeof afterLogin === 'function' ? afterLogin : null
      this.setData({ sheet: 'login' })
      return false
    },
    ensureHousehold(afterReady) {
      return this.ensureAuth(afterReady)
    },
    openLogin() {
      this.ensureAuth()
    },
    openFamilyMode() {
      if (!this.ensureAuth(() => this.openFamilyMode())) return
      this.setData({ sheet: 'familyMode', inviteCode: '' })
    },
    goCreateFamily() {
      this.closeSheet()
      navigate('family')
    },
    openJoinFamily() {
      this.setData({ sheet: 'joinFamily', inviteCode: '' })
    },
    inputInviteCode(event) {
      this.setData({ inviteCode: event.detail.value })
    },
    submitJoinCode() {
      const token = extractInviteToken(this.data.inviteCode)
      if (!token) return toast('先输入邀请码')
      if (!/^[A-Za-z0-9_-]{43}$/.test(token)) return toast('邀请码格式无效，请粘贴完整邀请码')
      this.closeSheet()
      navigate('invite', { token })
    },
    async confirmLogin() {
      if (this.data.loggingIn) return
      this.setData({ loggingIn: true })
      try {
        await getApp().login()
        const next = this.afterLogin
        this.afterLogin = null
        this.setData({ loggingIn: false, sheet: '' })
        await this.refresh()
        if (typeof this.syncRemote === 'function') {
          await this.syncRemote()
        }
        toast('登录成功')
        if (next) next()
      } catch (error) {
        this.setData({ loggingIn: false })
        toast(error.details?.[0]?.issue || error.message)
      }
    },
    back() {
      if (getCurrentPages().length > 1) wx.navigateBack();
      else navigate(({
        post: 'discover',
        recipe: 'recipes',
        edit: 'recipes',
        favs: 'me',
        publish: 'discover',
        family: 'me'
      })[name] || 'index')
    },
    go(event) {
      const {
        page,
        id,
        tab,
        from,
        arr,
        share,
        initialName,
        who
      } = dataOf(event);
      const params = {
        id,
        tab,
        from,
        arr,
        share,
        name: initialName,
        who
      }
      if (authPages.includes(page) && !this.ensureAuth(() => navigate(page, params))) return
      navigate(page, params)
    },
    async toggleDish(event) {
      const id = String(dataOf(event).id || '')
      if (!id) return
      if (!this.ensureAuth(() => this.toggleDish(event))) return
      const recipe = store.byId(id)
      if (!recipe) return
      const already = store.get().tonight.some(dish => dish.id === id)
      const targetSelected = !already
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        if (this.togglingDish === id) return
        this.togglingDish = id
        try {
          await kitchenApi.setDraftDish(store, id, targetSelected)
          if (typeof this.invalidateConfirmSubmission === 'function') {
            this.invalidateConfirmSubmission()
          }
          this.refresh()
          toast(recipe.name + (targetSelected ? ' 加进这一餐了' : ' 已移出'))
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        } finally {
          if (this.togglingDish === id) this.togglingDish = ''
        }
        return
      }
      store.change(data => store.toggle(data.tonight, id))
      this.refresh()
      toast(recipe.name + (store.get().tonight.some(dish => dish.id === id) ? ' 加进这一餐了' : ' 已移出'))
    },
    async meal(event) {
      const value = dataOf(event).value
      store.change(data => {
        data.mealType = value
      })
      if (typeof this.invalidateConfirmSubmission === 'function') {
        this.invalidateConfirmSubmission()
      }
      this.refresh()
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid && name !== 'confirm') {
        try {
          await kitchenApi.patchDraftMeta(store, { mealType: value })
          this.refresh()
        } catch (error) {
          await handleHouseholdError(this, error)
        }
      }
    },
    like(event) {
      const id = dataOf(event).id;
      if (!this.ensureAuth(() => {
        store.change(data => {
          const post = data.posts.find(item => item.id === id);
          if (post && !post.liked) {
            post.liked = true;
            post.likes += 1
          }
        });
        this.refresh()
      })) return;
      store.change(data => {
        const post = data.posts.find(item => item.id === id);
        if (post) {
          post.liked = !post.liked;
          post.likes += post.liked ? 1 : -1
        }
      });
      this.refresh()
    },
    closeSheet() {
      this.afterLogin = null
      this.setData({
        sheet: ''
      })
    },
    noop() {},
    openPick(list, handler, title = '挑一道菜') {
      const hasRecipes = store.get().recipes.length > 0
      this.pickHandler = handler;
      this.pickRows = list.map(recipe => store.recipeView(recipe));
      this.setData({
        sheet: 'pick',
        sheetTitle: title,
        filter: '',
        pickHasRecipes: hasRecipes,
        pickEmptyText: pickEmptyMessage(hasRecipes, ''),
        pickList: this.pickRows
      })
    },
    filterPick(event) {
      const filter = event.detail.value;
      const hasRecipes = store.get().recipes.length > 0
      this.setData({
        filter,
        pickHasRecipes: hasRecipes,
        pickEmptyText: pickEmptyMessage(hasRecipes, filter),
        pickList: this.pickRows.filter(row => (row.name + row.who + row.ingredientText).includes(filter.trim()))
      })
    },
    pick(event) {
      const id = String(dataOf(event).id || '');
      this.closeSheet();
      if (this.pickHandler) this.pickHandler(id)
    },
    photoSheet() {
      this.setData({
        sheet: 'photos'
      })
    },
    pickPhoto(event) {
      this.closeSheet();
      this.setPhoto(dataOf(event).key)
    },
    async devicePhoto() {
      if (this.data.uploading) return
      if (!this.ensureAuth()) return
      this.closeSheet()
      this.setData({uploading: true})
      try {
        const photo = await require('./photo').choosePhoto(wx, getApp().api)
        if (photo) this.setPhoto(photo.read_url, photo.object_key)
      } catch (error) { toast(error.details?.[0]?.issue || error.message) }
      finally { this.setData({uploading: false}) }
    },
    onShareAppMessage() {
      const id = this.query && this.query.id;
      const ctx = accountContext()
      if (name === 'post') {
        const post = store.get().posts.find(item => item.id === id) || store.seed.posts.find(item => item.id === id);
        if (post) return {
          title: post.title,
          path: url('post', {
            id
          }),
          imageUrl: store.image(post.img)
        }
      }
      if (name === 'recipe') {
        const dish = store.byId(id) || store.seed.recipes.find(item => item.id === id);
        if (dish) return {
          title: dish.name + ' · ' + ctx.familyTitle,
          path: url('recipe', {
            id
          }),
          imageUrl: store.image(dish.img)
        }
      }
      const rows = store.dishes();
      return {
        title: ctx.familyTitle + '今晚还想加点啥？',
        path: url('index'),
        imageUrl: rows.length && rows[0].pic || '/images/dishes/hsr.jpg'
      }
    }
  }, options.methods || {})
}
Object.assign(module.exports, {
  url,
  navigate,
  toast,
  ask,
  dataOf,
  photos,
  accountContext,
  pickEmptyMessage,
  extractInviteToken,
  handleHouseholdError
})
