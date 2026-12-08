const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const { hasSession, exitHousehold, isHouseholdOwner } = require('../shared/household')
const {
  dataOf,
  navigate,
  ask,
  toast,
  accountContext,
  handleHouseholdError
} = require('../shared/page')
const invite = require('../shared/invite')

function extractToken(raw) {
  const value = String(raw || '').trim()
  const match = value.match(/[?&]token=([A-Za-z0-9_-]{43})/)
  if (match) return match[1]
  return value
}

function buildLinks(data, household, isOwner = false) {
  const favN = data.posts.filter(post => post.collected).length + data.recipes.filter(recipe => recipe.fav).length
  const hasData = store.hasUserData(data)
  const links = [{
    label: '我的收藏',
    sub: `${favN} 条笔记和菜谱`,
    key: 'favs'
  }, {
    label: '录一道家里的菜',
    sub: household ? '家里人都能看到' : '记下自己的拿手做法',
    key: 'edit'
  }, {
    label: '厨房常备',
    sub: `${data.pantry.length} 样，买菜清单里不算`,
    key: 'pantry'
  }]
  if (household) {
    links.push({
      label: '邀请家人一起用',
      key: 'invite'
    })
  }
  links.push(hasData ? {
    label: '重置演示数据',
    sub: '恢复示例数据，或清空回到空状态',
    key: 'reset'
  } : {
    label: '加载演示数据',
    sub: '填入示例菜谱和安排，快速体验完整流程',
    key: 'loadDemo'
  })
  if (household) {
    links.push({
      label: isOwner ? '解散家庭' : '退出家庭',
      sub: isOwner ? '移出全部成员并停用当前家庭' : '退出当前家庭，不影响其他成员',
      key: isOwner ? 'dissolveHousehold' : 'leaveHousehold',
      danger: true
    })
  }
  links.push({
    label: '退出登录',
    key: 'logout'
  })
  return links
}

exports.me = {
  initial: {
    pantryName: '',
    inviteCode: '',
    ready: true,
    error: '',
    household: null,
    isOwner: false,
    exitingHousehold: false,
    members: [],
    soloName: '我',
    soloUser: store.avatar('我')
  },
  read(data, ctx = accountContext()) {
    const myName = ctx.me || store.actor()
    const mine = data.posts.filter(post => post.author === myName || (data.demo && post.author === store.seed.app.me))
    const serverStats = this.serverStats || null
    const top = serverStats && Array.isArray(serverStats.top_recipes)
      ? serverStats.top_recipes.map(tr => ({
        id: String(tr.recipe_id),
        name: tr.name,
        made: Number(tr.times_cooked) || 0,
        who: tr.specialty_name || '我'
      }))
      : data.recipes.filter(recipe => recipe.made).sort((left, right) => right.made - left.made).slice(0, 4)
    const soloLabel = data.demo ? store.seed.app.me : (ctx.me || '我')
    const targetHousehold = (this.data && this.data.household) || ctx.household
    const owner = Boolean((this.data && this.data.isOwner) || ctx.isOwner || isHouseholdOwner(targetHousehold, ctx.userId, this.data && this.data.members))
    const recipeCount = serverStats ? Number(serverStats.recipe_count) || 0 : data.recipes.length
    const cookCount = serverStats ? Number(serverStats.cook_count) || 0 : data.cookCount
    const statByUser = new Map((serverStats && Array.isArray(serverStats.members) ? serverStats.members : []).map(m => [String(m.user_id), m]))
    const currentMembers = (this.data && Array.isArray(this.data.members) ? this.data.members : []).map(member => {
      const ms = statByUser.get(String(member.user_id))
      if (!ms) return member
      return Object.assign({}, member, {
        recipeCount: Number(ms.specialty_count) || 0,
        madeCount: Number(ms.made_count) || 0
      })
    })
    return {
      soloName: soloLabel,
      soloUser: store.avatar(soloLabel),
      members: currentMembers,
      top: top.map(recipe => ({
        id: recipe.id,
        name: recipe.name,
        made: recipe.made,
        color: store.avatar(recipe.who).color,
        width: top[0] && top[0].made ? recipe.made / top[0].made * 100 : 0
      })),
      pantry: data.pantry,
      stats: [{
        value: recipeCount,
        label: '家里菜谱',
        page: 'recipes'
      }, {
        value: cookCount,
        label: '开饭次数'
      }, {
        value: mine.length,
        label: '我的笔记',
        page: 'favs',
        tab: '我的笔记'
      }, {
        value: mine.reduce((sum, post) => sum + post.likes, 0),
        label: '获赞'
      }],
      links: buildLinks(data, targetHousehold, owner)
    }
  },
  methods: Object.assign({}, invite, {
    exitHousehold,
    async refresh() {
      await require('../shared/household').refreshHousehold.call(this)
      if (this.data.loggedIn) {
        const [, stats] = await Promise.all([
          kitchenApi.syncRecipes(store).catch(() => {}),
          kitchenApi.fetchStats(store).catch(() => null),
          kitchenApi.fetchPantry(store).catch(() => null)
        ])
        this.serverStats = stats
      } else {
        this.serverStats = null
      }
      const ctx = accountContext()
      const household = this.data.household
      const next = exports.me.read.call(this, store.get(), Object.assign({}, ctx, {
        loggedIn: this.data.loggedIn,
        household,
        isOwner: this.data.isOwner,
        me: this.data.me || ctx.me
      }))
      this.setData(Object.assign({
        loggedIn: hasSession(getApp()?.api)
      }, next))
    },
    login() {
      this.openLogin()
    },
    logout() {
      ask('退出登录？', '退出后仍可浏览发现内容，再次登录可恢复账号数据。', '退出', () => {
        getApp().logout()
        this.refresh()
        toast('已退出')
      })
    },
    openFamilyMode() {
      if (!this.ensureAuth()) return
      this.setData({ sheet: 'familyMode' })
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
      const token = extractToken(this.data.inviteCode)
      if (!token) return toast('先输入邀请码')
      if (!/^[A-Za-z0-9_-]{43}$/.test(token)) return toast('邀请码格式无效，请粘贴完整邀请码')
      this.closeSheet()
      navigate('invite', { token })
    },
    stat(event) {
      const {
        page,
        tab
      } = dataOf(event);
      if (page) navigate(page, {
        tab
      })
    },
    action(event) {
      const {
        key
      } = dataOf(event);
      if (key === 'logout') return this.logout()
      if (key === 'leaveHousehold' || key === 'dissolveHousehold') return this.exitHousehold()
      if (key === 'loadDemo') {
        store.loadDemo()
        this.refresh()
        return toast('已加载演示数据')
      }
      if (key === 'reset') {
        if (typeof wx !== 'undefined' && wx.showActionSheet) {
          return wx.showActionSheet({
            itemList: ['恢复默认示例数据', '清空为无数据状态'],
            success: res => {
              if (res.tapIndex === 0) {
                store.loadDemo()
                this.refresh()
                toast('已恢复演示数据')
              } else if (res.tapIndex === 1) {
                store.reset()
                this.refresh()
                toast('已清空本地数据')
              }
            }
          })
        }
        return ask('重置本地数据？', '录入的菜、发的笔记、点赞收藏都会清掉，回到空状态。', '清空', () => {
          store.reset()
          this.refresh()
          toast('已清空')
        })
      }
      if (key === 'invite') return this.invite()
      if (key === 'pantry') this.setData({
        sheet: key,
        pantryName: ''
      });
      else navigate(key)
    },
    inputPantry(event) {
      this.setData({
        pantryName: event.detail.value
      })
    },
    async addPantry() {
      const name = this.data.pantryName.trim();
      if (!name) return;
      if (store.get().pantry.includes(name)) return toast('已经在常备里了');
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        try {
          await kitchenApi.addPantry(store, name)
          this.setData({ pantryName: '' })
          this.setData(exports.me.read.call(this, store.get()))
          toast('已加入厨房常备')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.pantry.push(name)
      });
      this.setData({
        pantryName: ''
      });
      this.setData(exports.me.read.call(this, store.get()))
    },
    async removePantry(event) {
      const {
        name
      } = dataOf(event);
      const { api, hid } = await kitchenApi.resolveKitchenContext(store)
      if (api && hid) {
        try {
          await kitchenApi.removePantry(store, name)
          this.setData(exports.me.read.call(this, store.get()))
          toast(name + ' 不再算常备')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
        return
      }
      store.change(data => {
        data.pantry = data.pantry.filter(item => item !== name)
      });
      this.setData(exports.me.read.call(this, store.get()))
      toast(name + ' 不再算常备')
    }
  })
}
exports.extractToken = extractToken
exports.buildLinks = buildLinks
