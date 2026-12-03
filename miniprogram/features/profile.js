const store = require('../model/store')
const {
  dataOf,
  navigate,
  ask,
  toast
} = require('../shared/page')
const members = data => store.seed.members.map(member => {
  const dishes = data.recipes.filter(recipe => recipe.source === 'family' && recipe.who === member.name)
  return Object.assign({}, member, {
    user: store.avatar(member.name),
    count: dishes.length,
    made: dishes.reduce((sum, recipe) => sum + recipe.made, 0),
    dishes: dishes.map(recipe => store.recipeView(recipe))
  })
})
const invite = {
  invite() {
    this.setData({
      sheet: 'invite'
    })
  },
  sendInvite() {
    this.closeSheet();
    toast('本地演示，不会真的发出邀请')
  }
}
exports.me = {
  initial: {
    pantryName: ''
  },
  read(data) {
    const mine = data.posts.filter(post => post.author === store.seed.app.me),
      favN = data.posts.filter(post => post.collected).length + data.recipes.filter(recipe => recipe.fav).length
    const top = data.recipes.filter(recipe => recipe.made).sort((left, right) => right.made - left.made).slice(0, 4)
    return {
      user: store.avatar(store.seed.app.me),
      members: members(data),
      top: top.map(recipe => ({
        id: recipe.id,
        name: recipe.name,
        made: recipe.made,
        color: store.avatar(recipe.who).color,
        width: recipe.made / top[0].made * 100
      })),
      pantry: data.pantry,
      stats: [{
        value: data.recipes.length,
        label: '家里菜谱',
        page: 'recipes'
      }, {
        value: data.cookCount,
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
      links: [{
        label: '我的收藏',
        sub: `${favN} 条笔记和菜谱`,
        key: 'favs'
      }, {
        label: '录一道家里的菜',
        sub: '家里人都能看到',
        key: 'edit'
      }, {
        label: '厨房常备',
        sub: `${data.pantry.length} 样，买菜清单里不算`,
        key: 'pantry'
      }, {
        label: '邀请家人一起用',
        key: 'invite'
      }, {
        label: '重置演示数据',
        sub: '回到第一次打开时的样子',
        key: 'reset'
      }]
    }
  },
  methods: Object.assign({}, invite, {
    login() {
      getApp().login().then(() => { this.refresh(); toast('登录成功') }).catch(error => toast(error.message))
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
      if (key === 'reset') return ask('重置演示数据？', '录入的菜、发的笔记、点赞收藏都会清掉。', '重置', () => {
        store.reset();
        this.refresh();
        toast('已重置')
      });
      if (key === 'pantry' || key === 'invite') this.setData({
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
    addPantry() {
      const name = this.data.pantryName.trim();
      if (!name) return;
      if (store.get().pantry.includes(name)) return toast('已经在常备里了');
      store.change(data => {
        data.pantry.push(name)
      });
      this.setData({
        pantryName: ''
      });
      this.refresh()
    },
    removePantry(event) {
      const {
        name
      } = dataOf(event);
      store.change(data => {
        data.pantry = data.pantry.filter(item => item !== name)
      });
      this.refresh();
      toast(name + ' 不再算常备')
    }
  })
}
exports.family = {
  read(data) {
    return {
      members: members(data),
      cookCount: data.cookCount
    }
  },
  methods: invite
}
