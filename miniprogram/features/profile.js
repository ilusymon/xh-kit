const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const { refreshHousehold, exitHousehold, isHouseholdOwner } = require('../shared/household')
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
    value: `${favN}`,
    key: 'favs',
    icon: '/images/menu-star.svg'
  }, {
    label: '录一道家里的菜',
    key: 'edit',
    icon: '/images/menu-edit.svg'
  }, {
    label: '厨房常备',
    value: `${data.pantry.length} 样`,
    key: 'pantry',
    icon: '/images/menu-pantry.svg'
  }]
  if (household) {
    links.push({
      label: '邀请家人一起用',
      key: 'invite',
      icon: '/images/menu-invite.svg'
    })
  }
  links.push(hasData ? {
    label: '重置演示数据',
    key: 'reset',
    icon: '/images/menu-refresh.svg'
  } : {
    label: '加载演示数据',
    key: 'loadDemo',
    icon: '/images/menu-refresh.svg'
  })
  if (household) {
    links.push({
      label: isOwner ? '解散家庭' : '退出家庭',
      key: isOwner ? 'dissolveHousehold' : 'leaveHousehold',
      danger: true,
      icon: '/images/menu-danger.svg'
    })
  }
  links.push({
    label: '退出登录',
    key: 'logout',
    icon: '/images/menu-logout.svg'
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
  read(data, ctx = accountContext(), members = this.data.members, serverStats = this.data.serverStats) {
    const myName = ctx.me || store.actor()
    const mine = data.posts.filter(post => post.author === myName || (data.demo && post.author === store.seed.app.me))
    const top = serverStats && Array.isArray(serverStats.top_recipes)
      ? serverStats.top_recipes.map(tr => ({
        id: String(tr.recipe_id),
        name: tr.name,
        made: Number(tr.times_cooked) || 0,
        who: tr.specialty_name || '我'
      }))
      : data.recipes.filter(recipe => recipe.made).sort((left, right) => right.made - left.made).slice(0, 4)
    const soloLabel = data.demo ? store.seed.app.me : (ctx.me || '我')
    const targetHousehold = ctx.household
    const owner = ctx.isOwner || isHouseholdOwner(targetHousehold, ctx.userId, members)
    const recipeCount = serverStats ? Number(serverStats.recipe_count) || 0 : data.recipes.length
    const cookCount = serverStats ? Number(serverStats.cook_count) || 0 : data.cookCount
    const statByUser = new Map((serverStats && Array.isArray(serverStats.members) ? serverStats.members : []).map(m => [String(m.user_id), m]))
    const currentMembers = (members || []).map(member => {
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
      await refreshHousehold.call(this, async snapshot => {
        const [, stats] = await Promise.all([
          kitchenApi.syncRecipes(store).catch(() => {}),
          kitchenApi.fetchStats(store).catch(() => null),
          kitchenApi.fetchPantry(store).catch(() => null)
        ])
        const serverStats = stats || (this.householdScope === store.getScope() && this.data.serverStats) || null
        return {serverStats, ...exports.me.read.call(this, store.get(), accountContext(), snapshot.members, serverStats)}
      })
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
