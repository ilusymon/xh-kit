const store = require('../model/store')
const tabs = ['index', 'recipes', 'discover', 'me']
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

function nativePhoto(callback) {
  wx.chooseMedia({
    count: 1,
    mediaType: ['image'],
    sourceType: ['album', 'camera'],
    success: result => {
      const path = result.tempFiles[0].tempFilePath;
      const target = wx.env.USER_DATA_PATH + '/' + store.uid('photo') + '.' + ((path.match(/\.(jpe?g|png|webp|heic)$/i) || [])[1] || 'jpg');
      wx.getFileSystemManager().copyFile({
        srcPath: path,
        destPath: target,
        success: () => callback(target),
        fail: () => toast('照片保存失败，请重试')
      })
    },
    fail: error => {
      if (!/cancel/.test(error.errMsg || '')) toast('无法读取照片，可选用示例图')
    }
  })
}

function navigate(page, params, replace) {
  if (tabs.includes(page)) return wx.switchTab({
    url: url(page)
  });
  wx[replace ? 'redirectTo' : 'navigateTo']({
    url: url(page, params)
  })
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
      me: store.seed.app.me,
      sheet: '',
      filter: '',
      photoOptions: photos.map(key => ({
        key,
        pic: store.image(key)
      }))
    }, options.initial || {}),
    async onLoad(query) {
      this.loadingPage = true
      await getApp().ready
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
      if (options.start) options.start.call(this, this.query)
      this.loadingPage = false
      this.refresh()
    },
    onShow() {
      if (!this.loadingPage) this.refresh()
    },
    refresh() {
      this.setData(options.read.call(this, store.get()) || {})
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
        initialName
      } = dataOf(event);
      navigate(page, {
        id,
        tab,
        from,
        arr,
        name: initialName
      })
    },
    toggleDish(event) {
      const {
        id
      } = dataOf(event), recipe = store.byId(id);
      if (!recipe) return;
      store.change(data => store.toggle(data.tonight, id));
      this.refresh();
      toast(recipe.name + (store.get().tonight.some(dish => dish.id === id) ? ' 加进这一餐了' : ' 已移出'))
    },
    meal(event) {
      store.change(data => {
        data.mealType = dataOf(event).value
      });
      this.refresh()
    },
    like(event) {
      const id = dataOf(event).id;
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
      this.setData({
        sheet: ''
      })
    },
    noop() {},
    openPick(list, handler, title = '挑一道菜') {
      this.pickHandler = handler;
      this.pickRows = list.map(recipe => store.recipeView(recipe));
      this.setData({
        sheet: 'pick',
        sheetTitle: title,
        filter: '',
        pickList: this.pickRows
      })
    },
    filterPick(event) {
      const filter = event.detail.value;
      this.setData({
        filter,
        pickList: this.pickRows.filter(row => (row.name + row.who + row.ingredientText).includes(filter.trim()))
      })
    },
    pick(event) {
      const id = dataOf(event).id;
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
    devicePhoto() {
      this.closeSheet();
      nativePhoto(value => this.setPhoto(value))
    },
    onShareAppMessage() {
      const id = this.query.id;
      if (name === 'post') {
        const post = store.seed.posts.find(item => item.id === id);
        if (post) return {
          title: post.title,
          path: url('post', {
            id
          }),
          imageUrl: store.image(post.img)
        }
      }
      if (name === 'recipe') {
        const dish = store.seed.recipes.find(item => item.id === id);
        if (dish) return {
          title: dish.name + ' · 林家的小灶',
          path: url('recipe', {
            id
          }),
          imageUrl: store.image(dish.img)
        }
      }
      const rows = store.dishes();
      return {
        title: '林家今晚还想加点啥？',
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
  photos
})
