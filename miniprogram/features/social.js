const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const {
  dataOf,
  navigate,
  toast,
  accountContext
} = require('../shared/page')
const favTabs = ['收藏的笔记', '收藏的菜谱', '我的笔记']

function discoverEmpty(tab, loggedIn, hasFollowing) {
  if (tab === '关注' && !loggedIn) {
    return {
      emptyTitle: '登录后查看关注的人',
      emptyDesc: '不登录也能逛「推荐」和「附近」',
      emptyAction: 'login'
    }
  }
  if (tab === '关注' && !hasFollowing) {
    return {
      emptyTitle: '还没有关注的人',
      emptyDesc: '在「推荐」里看到喜欢的作者，点进笔记就能关注',
      emptyAction: 'recommend'
    }
  }
  if (tab === '关注') {
    return {
      emptyTitle: '关注的人还没发这类笔记',
      emptyDesc: '换个频道看看，或者自己晒一晒',
      emptyAction: ''
    }
  }
  return {
    emptyTitle: '没找到相关笔记',
    emptyDesc: '换个频道看看，或者自己晒一晒',
    emptyAction: ''
  }
}

function request(path, data = {}, method = 'GET') {
  const { api, loggedIn } = kitchenApi.getHouseholdContext()
  return api.request({ path, method, data, auth: loggedIn }).then(response => response.data)
}

function noteModel(row) {
  const recipe = kitchenApi.fromServerRecipe(row.recipe)
  const uid = accountContext().userId
  return {
    remote: true, hasRecipe: !!row.recipe_id, id: row.id, author: row.author, authorId: row.author_id,
    self: uid === row.author_id, title: row.title, body: row.body,
    img: row.cover_url, ratio: row.cover_ratio, tags: row.channels,
    liked: row.liked, likes: row.likes, collected: row.favorited, collects: row.favorites,
    following: row.following, commentCount: row.comments, comments: [],
    date: kitchenApi.shanghaiDate(row.published_at), attachment: recipe,
    dist: row.distance_m == null ? null : (row.distance_m / 1000).toFixed(2),
    familyRecipeId: row.local_recipe_id && row.local_recipe_id === row.recipe_id ? row.local_recipe_id : '',
    savedAs: row.local_recipe_id || ''
  }
}

function message(error) { return error.details?.[0]?.issue || error.message || '请求失败，请重试' }

function locate() {
  return new Promise((resolve, reject) => wx.getLocation({
    type: 'gcj02',
    success: ({ latitude, longitude }) => resolve({ latitude, longitude }),
    fail: () => reject(new Error('未能获取位置，请检查微信定位权限'))
  }))
}

async function fetchFeed(page, more = false, restore = false) {
  const { tab, channel, queryText } = page.data
  const feed = { '推荐': 'recommended', '关注': 'following', '附近': 'nearby', '我的笔记': 'mine', '收藏的笔记': 'favorites' }[tab]
  if (more && (!page.data.nextCursor || page.data.loadingMore)) return
  const seq = page.feedSeq = (page.feedSeq || 0) + 1
  const scope = store.getScope()
  const current = () => seq === page.feedSeq && scope === store.getScope()
  const queryKey = JSON.stringify([scope, feed, queryText, channel])
  const pages = restore && page.feedKey === queryKey ? page.loadedPages || 1 : 1
  const cursor = more && page.data.nextCursor
  const previous = more ? page.noteRows || [] : []
  if (!more) {
    page.noteRows = []
    page.setData({ columns: [[], []], count: 0, nextCursor: null })
  }
  page.setData({ loadingMore: true, feedError: '' })
  try {
    if (!feed || (feed === 'following' && !accountContext().loggedIn)) return
    const query = { feed }
    if (channel && channel !== '推荐') query.channel = channel
    if (queryText && queryText.trim()) query.q = queryText.trim()
    if (cursor) query.cursor = cursor
    if (feed === 'nearby') {
      const position = page.position || await locate()
      if (!current()) return
      page.position = position
      Object.assign(query, position)
    }
    const rows = previous.slice()
    for (let index = 0; index < pages; index++) {
      const result = await request('/notes', { ...query })
      if (!current()) return
      rows.push(...result.items.map(noteModel))
      page.noteRows = rows
      page.feedKey = queryKey
      page.loadedPages = more ? page.loadedPages + 1 : index + 1
      page.setData({ columns: store.waterfall(rows), count: rows.length, nextCursor: result.next_cursor })
      if (!result.next_cursor) break
      query.cursor = result.next_cursor
    }
    if (feed === 'following' && !rows.length) {
      const stats = await request('/personal/note-stats')
      if (current()) {
        page.hasFollowing = stats.following > 0
        page.setData(discoverEmpty(tab, true, page.hasFollowing))
      }
    }
  } catch (error) {
    if (current()) page.setData({ feedError: message(error) })
  } finally {
    if (current()) page.setData({ loadingMore: false })
  }
}

async function like(event) {
  if (!this.ensureAuth(() => this.like(event))) return
  const id = dataOf(event).id
  const row = this.noteRows?.find(item => item.id === id) || this.detail
  if (!row || this.liking) return
  this.liking = true
  try {
    const result = await request('/notes/' + id + '/like', { enabled: !row.liked }, 'PUT')
    const currentRow = this.noteRows?.find(item => item.id === id) || this.detail
    if (currentRow?.id !== id) return
    Object.assign(currentRow, { liked: result.liked, likes: result.likes })
    if (this.noteRows) this.setData({ columns: store.waterfall(this.noteRows) })
    else this.refresh()
  } catch (error) { toast(message(error)) }
  finally { this.liking = false }
}

const listMethods = {
  like,
  moreNotes() { return fetchFeed(this, Boolean(this.data.nextCursor)) },
  onReachBottom() { if (this.data.nextCursor) return this.moreNotes() }
}

exports.discover = {
  publicRead: true,
  initial: { tabs: ['关注', '推荐', '附近'], tab: '推荐', channel: '推荐', queryText: '', searching: false },
  sync() { return fetchFeed(this, false, true) },
  read(data, ctx = accountContext()) {
    return discoverEmpty(this.data.tab, ctx.loggedIn, this.hasFollowing !== false)
  },
  methods: {
    ...listMethods,
    choose(event) {
      const { field, value } = dataOf(event)
      this.setData({ [field]: value })
      if (field === 'tab') this.position = null
      this.refresh()
      return fetchFeed(this)
    },
    goRecommend() {
      this.setData({ tab: '推荐', channel: '推荐', searching: false, queryText: '' })
      this.refresh()
      return fetchFeed(this)
    },
    search(event) {
      this.setData({ queryText: event.detail.value })
      return fetchFeed(this)
    },
    toggleSearch() {
      this.setData({ searching: !this.data.searching, queryText: '' })
      return fetchFeed(this)
    }
  }
}

function submitOnce(page, path, data) {
  const { api, userId } = kitchenApi.getHouseholdContext()
  const key = JSON.stringify([userId, path, data])
  if (page.submissionKey !== key) {
    page.submission = api.createSubmission({ path, data })
    page.submissionKey = key
  }
  return page.submission.send()
}

async function loadComments(page, more) {
  const cursor = more && page.data.commentCursor
  if (more && (!cursor || page.data.commentLoading)) return
  const seq = page.commentSeq = (page.commentSeq || 0) + 1
  page.setData({ commentLoading: true, commentError: '' })
  try {
    const id = page.query.id
    const result = await request('/notes/' + id + '/comments', cursor ? { cursor } : {})
    if (page.commentSeq !== seq || !page.detail) return
    const comments = result.items.map(row => ({
      id: row.id, who: row.author, text: row.body, date: kitchenApi.shanghaiDate(row.created_at),
      self: row.author_id === accountContext().userId, isAuthor: row.author_id === page.detail.authorId
    }))
    page.detail.comments = more ? page.detail.comments.concat(comments) : comments
    page.setData({ commentCursor: result.next_cursor })
    page.refresh()
  } catch (error) { if (page.commentSeq === seq) page.setData({ commentError: message(error) }) }
  finally { if (page.commentSeq === seq) page.setData({ commentLoading: false }) }
}

exports.post = {
  publicRead: true,
  initial: { comment: '', focused: false },
  async sync() {
    const seq = this.syncSeq
    const scope = store.getScope()
    if (this.commentScope !== scope) {
      this.setData({ comment: '', canSend: false, focused: false })
      this.commentScope = scope
    }
    const { hid } = await kitchenApi.resolveKitchenContext(store)
    try {
      const row = await request('/notes/' + this.query.id, hid ? { household_id: hid } : {})
      if (seq !== this.syncSeq) return
      this.detail = noteModel(row)
      this.setData({ commentCursor: null })
      if (row.local_recipe_id) await kitchenApi.syncDraft(store)
      await loadComments(this, false)
    } catch (error) {
      if (error.code !== 'RESOURCE_NOT_FOUND') throw error
      if (seq === this.syncSeq) this.detail = null
    }
  },
  read() {
    const post = this.detail && store.postView(this.detail)
    if (post?.savedAs && post.recipe) post.recipe.selected = store.get().tonight.some(item => item.id === post.savedAs)
    return { post: post || null, following: !!post?.following }
  },
  methods: {
    like,
    async follow() {
      if (!this.ensureAuth(() => this.follow()) || this.followingBusy) return
      this.followingBusy = true
      try {
        const result = await request('/authors/' + this.detail.authorId + '/follow', { enabled: !this.detail.following }, 'PUT')
        this.detail.following = result.following
        this.refresh()
      } catch (error) { toast(message(error)) }
      finally { this.followingBusy = false }
    },
    async collect() {
      if (!this.ensureAuth(() => this.collect()) || this.collecting) return
      this.collecting = true
      try {
        const result = await request('/notes/' + this.query.id + '/favorite', { enabled: !this.detail.collected }, 'PUT')
        Object.assign(this.detail, { collected: result.favorited, collects: result.favorites })
        this.refresh()
      } catch (error) { toast(message(error)) }
      finally { this.collecting = false }
    },
    typeComment(event) {
      if (!this.ensureAuth()) return
      this.setData({ comment: event.detail.value, canSend: !!event.detail.value.trim() })
    },
    focusComment() { if (this.ensureAuth()) this.setData({ focused: true }) },
    blurComment() { this.setData({ focused: false }) },
    moreComments() { return loadComments(this, !!this.data.commentCursor) },
    async send() {
      if (!this.ensureAuth(() => this.send()) || this.sending) return
      const body = this.data.comment.trim()
      if (!body) return
      this.sending = true
      try {
        await submitOnce(this, '/notes/' + this.query.id + '/comments', { body })
        this.submissionKey = ''
        if (body === this.data.comment.trim()) this.setData({ comment: '', canSend: false, focused: false })
        this.detail.commentCount++
        await loadComments(this, false)
      } catch (error) { toast(message(error)) }
      finally { this.sending = false }
    },
    async save(name = '') {
      if (!this.ensureAuth(() => this.save()) || this.saving) return
      this.saving = true
      try {
        const { hid } = await kitchenApi.resolveKitchenContext(store)
        const data = typeof name === 'string' && name ? { name } : {}
        const result = await request('/households/' + hid + '/notes/' + this.query.id + '/imports', data, 'POST')
        this.detail.savedAs = result.id
        if (!this.detail.collected) this.detail.collects++
        this.detail.collected = true
        this.refresh()
        const refreshError = await this.syncRemote()
        if (refreshError) throw refreshError
        toast('已存进我家菜谱')
      } catch (error) {
        if (error.code === 'RECIPE_NAME_TAKEN') {
          wx.showModal({
            title: '家中已有同名菜谱', editable: true, placeholderText: '给副本起个新名字（最多 12 字）',
            success: res => { if (res.confirm && res.content?.trim()) this.save(res.content.trim()) }
          })
        } else toast(message(error))
      } finally { this.saving = false }
    },
    async toggleDish(event) {
      try {
        const id = dataOf(event).id
        await kitchenApi.setDraftDish(store, id, !this.data.post.recipe.selected)
        this.refresh()
      } catch (error) { toast(message(error)) }
    }
  }
}

exports.favs = {
  initial: { tabs: favTabs, tab: favTabs[0] },
  start(query) { if (favTabs.includes(query.tab)) this.setData({ tab: query.tab }) },
  async sync() {
    if (this.data.tab === favTabs[1]) {
      await fetchFeed(this)
      const recipes = await kitchenApi.syncRecipes(store, { favorited: true })
      this.setData({ recipes: recipes.map(r => store.recipeView(r)) })
    } else await fetchFeed(this, false, true)
  },
  methods: {
    ...listMethods,
    async select(event) {
      this.setData({ tab: dataOf(event).value })
      const error = await this.syncRemote()
      if (error) toast(message(error))
    }
  }
}
exports.discoverEmpty = discoverEmpty

exports.publish = {
  initial: { title: '', body: '', images: [], tags: ['家常菜'], rid: '', img: '', location: null },
  async sync() {
    const scope = store.getScope()
    const { api, hid, app } = await kitchenApi.resolveKitchenContext(store)
    const kitchen = this.query.householdId || hid
    const recipes = await kitchenApi.listAll(api, '/households/' + kitchen + '/recipes')
    if (scope !== store.getScope()) return
    this.setData({ recipes: recipes.map(({ id, name }) => ({ id, name })) })
    if (this.formScope === scope) {
      if (this.data.rid && !recipes.some(recipe => recipe.id === this.data.rid)) this.setData({ rid: '' })
      return
    }
    const mealId = this.query.arr || (this.query.from === 'order' ? store.get().lastCompletedId : '')
    const rawMeal = mealId ? await request('/households/' + kitchen + '/meals/' + mealId) : null
    if (mealId && rawMeal?.status !== 'completed') throw new Error('只能从已完成的餐次晒菜')
    if (scope !== store.getScope()) return
    this.formScope = scope
    this.mealId = mealId
    this.publishHid = kitchen
    this.sourceKitchen = app.account?.homes?.find(home => home.id === kitchen)?.name
    const meal = rawMeal && kitchenApi.mapMealToArrangement(store, rawMeal)
    this.coverKeys = new Map()
    this.ratios = new Map()
    const rows = meal ? store.dishes(meal) : []
    rows.forEach(r => { if (r.cover_key && r.pic) this.coverKeys.set(r.pic, r.cover_key) })
    const images = [...this.coverKeys.keys()]
    const first = rows.find(r => recipes.some(recipe => recipe.id === r.id))
    this.setData({
      fromOrder: !!meal, title: meal ? '这餐做了' + rows.length + '道菜' : '',
      body: meal ? rows.map(r => r.name).join('、') + '，今天都做完啦。' : '',
      images, img: images[0] || '', rid: first?.id || '', tags: ['家常菜'], location: null
    })
  },
  read(data, ctx = accountContext()) {
    return {
      identityLabel: [ctx.me, this.sourceKitchen || ctx.household?.name].filter(Boolean).join(' · '),
      choices: this.data.images.map(key => ({ key, pic: key })),
      channels: store.seed.enums.channels.slice(1).map(name => ({ name, on: this.data.tags.includes(name) }))
    }
  },
  methods: {
    type(event) { this.setData({ [dataOf(event).field]: event.detail.value }) },
    attach(event) { this.setData({ rid: dataOf(event).id || '' }) },
    photo(event) { this.setData({ img: dataOf(event).key }) },
    setPhoto(img, key, ratio) {
      this.coverKeys.set(img, key)
      if (ratio) this.ratios.set(img, ratio)
      this.setData({ img, images: [...new Set([img, ...this.data.images])] })
      this.refresh()
    },
    tag(event) {
      const { name } = dataOf(event), tags = this.data.tags
      this.setData({ tags: tags.includes(name) ? tags.filter(tag => tag !== name) : tags.concat(name) })
      this.refresh()
    },
    async toggleLocation() {
      if (this.data.location) return this.setData({ location: null })
      try { this.setData({ location: await locate() }) }
      catch (error) { toast(message(error)) }
    },
    async publish() {
      if (!this.ensureAuth(() => this.publish()) || this.publishing || this.data.uploading) return
      const { title, body, img, tags, rid, location } = this.data
      if (!title.trim() || Array.from(title.trim()).length > 20) return toast('标题须为 1–20 字')
      if (!this.coverKeys?.has(img)) return toast('请选择一张照片')
      if (!tags.length) return toast('请选择频道')
      this.publishing = true
      this.setData({ posting: true })
      try {
        let ratio = this.ratios.get(img)
        if (!ratio) {
          const info = await new Promise((resolve, reject) => wx.getImageInfo({ src: img, success: resolve, fail: reject }))
          ratio = info.height / info.width
          this.ratios.set(img, ratio)
        }
        if (store.getScope() !== this.formScope) throw new Error('厨房已切换，请重新打开发布页')
        const data = { title: title.trim(), body: body.trim(), cover_key: this.coverKeys.get(img), cover_ratio: ratio, channels: tags, ...location }
        if (rid) data.recipe_id = rid
        if (this.mealId) data.meal_id = this.mealId
        const { data: note } = await submitOnce(this, '/households/' + this.publishHid + '/notes', data)
        navigate('post', { id: note.id }, true)
      } catch (error) { toast(message(error)) }
      finally { this.publishing = false; this.setData({ posting: false }) }
    }
  }
}
