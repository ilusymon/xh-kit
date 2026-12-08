const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const {
  dataOf,
  navigate,
  toast,
  photos,
  accountContext
} = require('../shared/page')
const favTabs = ['收藏的笔记', '收藏的菜谱', '我的笔记']
const current = page => store.get().posts.find(post => post.id === page.query.id)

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

exports.discover = {
  initial: {
    tabs: ['关注', '推荐', '附近'],
    tab: '推荐',
    channel: '推荐',
    searching: false,
    queryText: '',
    emptyTitle: '没找到相关笔记',
    emptyDesc: '换个频道看看，或者自己晒一晒',
    emptyAction: ''
  },
  read(data, ctx = accountContext()) {
    const {
      tab,
      channel,
      queryText
    } = this.data, query = queryText.trim()
    let posts = data.posts.filter(post => (channel === '推荐' || post.tags.includes(channel)) && (!query || (post.title + post.body + post.author + post.tags.join('')).includes(query)))
    if (tab === '关注') posts = posts.filter(post => data.following.includes(post.author))
    if (tab === '附近') posts = posts.filter(post => post.dist != null).sort((left, right) => left.dist - right.dist)
    return Object.assign({
      columns: store.waterfall(posts),
      count: posts.length,
      following: data.following.map(store.avatar)
    }, discoverEmpty(tab, ctx.loggedIn, data.following.length > 0))
  },
  methods: {
    choose(event) {
      const {
        field,
        value
      } = dataOf(event);
      this.setData({
        [field]: value
      });
      this.refresh()
    },
    goRecommend() {
      this.setData({
        tab: '推荐',
        channel: '推荐',
        searching: false,
        queryText: ''
      });
      this.refresh()
    },
    search(event) {
      this.setData({
        queryText: event.detail.value
      });
      this.refresh()
    },
    toggleSearch() {
      this.setData({
        searching: !this.data.searching,
        queryText: ''
      });
      this.refresh()
    }
  }
}
exports.post = {
  initial: {
    comment: '',
    focused: false
  },
  read(data) {
    const post = current(this);
    return {
      post: post ? store.postView(post) : null,
      following: !!post && data.following.includes(post.author)
    }
  },
  methods: {
    follow() {
      if (!this.ensureAuth(() => this.follow())) return;
      const post = current(this);
      if (!post) return;
      const name = post.author;
      store.change(data => {
        data.following = data.following.includes(name) ? data.following.filter(item => item !== name) : data.following.concat(name)
      });
      this.refresh();
      toast(store.get().following.includes(name) ? '关注了，在「关注」里能看到' : '取消关注')
    },
    collect() {
      if (!this.ensureAuth(() => this.collect())) return;
      const post = current(this);
      if (!post) return;
      store.change(() => {
        post.collected = !post.collected;
        post.collects += post.collected ? 1 : -1
      });
      this.refresh();
      toast(post.collected ? '收藏了，在「我的 · 收藏」里' : '取消收藏')
    },
    typeComment(event) {
      if (!this.ensureAuth()) return;
      const comment = event.detail.value;
      this.setData({
        comment,
        canSend: !!comment.trim()
      })
    },
    focusComment() {
      if (!this.ensureAuth()) return;
      this.setData({
        focused: true
      })
    },
    blurComment() {
      this.setData({
        focused: false
      })
    },
    send() {
      if (!this.ensureAuth(() => this.send())) return;
      const text = this.data.comment.trim();
      if (!text) return;
      const post = current(this);
      if (!post) return;
      store.change(() => {
        post.comments.push({
          who: store.actor(),
          text,
          date: store.today()
        })
      });
      this.setData({
        comment: '',
        canSend: false,
        focused: false
      });
      this.refresh();
      toast('评论发出去了')
    },
    save() {
      if (!this.ensureAuth(() => this.save())) return;
      const post = current(this),
        recipe = post && store.attached(post);
      if (!recipe || post.savedAs || post.familyRecipeId) return
      store.change(data => {
        const id = 'd_' + recipe.id;
        if (!store.byId(id)) data.recipes.push(Object.assign(store.clone(recipe), {
          id,
          who: post.author,
          source: 'discover',
          from: post.author,
          createdBy: store.actor(),
          made: 0,
          last: null,
          fav: false,
          note: ''
        }));
        post.savedAs = id;
        if (!post.collected) {
          post.collected = true;
          post.collects++
        }
      });
      this.refresh();
      toast('存进家里菜谱 · ' + recipe.cat)
    }
  }
}
exports.publish = {
  initial: {
    title: '',
    body: '',
    tags: ['家常菜']
  },
  start(query) {
    const arr = store.arrangement(query.arr || (query.from === 'order' ? store.get().lastCompletedId : '')),
      rows = arr ? store.dishes(arr) : []
    this.coverKeys = new Map(rows.filter(row => row.cover_key).map(row => [row.img, row.cover_key]))
    const images = [...new Set(rows.map(row => row.img).filter(Boolean).concat(photos))];
    this.setData({
      fromOrder: !!arr,
      images,
      img: images[0],
      title: arr ? '今晚吃了 ' + rows.length + ' 道' : '',
      body: arr ? rows.map(row => row.name).join('、') + '，今天都做完啦。' : '',
      rid: rows[0] && store.byId(rows[0].id) ? rows[0].id : ''
    })
  },
  read(data, ctx = accountContext()) {
    const me = ctx.me || store.actor()
    const identityLabel = ctx.household ? (me + ' · ' + ctx.household.name) : (data.demo ? (store.seed.app.me + ' · ' + store.seed.app.family) : me)
    return {
      identityLabel,
      choices: (this.data.images || photos).map(key => ({
        key,
        pic: store.image(key)
      })),
      recipes: data.recipes.map(({
        id,
        name
      }) => ({
        id,
        name
      })),
      channels: store.seed.enums.channels.slice(1).map(name => ({
        name,
        on: this.data.tags.includes(name)
      }))
    }
  },
  methods: {
    type(event) {
      this.setData({
        [dataOf(event).field]: event.detail.value
      })
    },
    attach(event) {
      this.setData({
        rid: dataOf(event).id || ''
      })
    },
    photo(event) {
      this.setPhoto(dataOf(event).key)
    },
    setPhoto(img, key) {
      if (key) this.coverKeys.set(img, key)
      this.setData({
        img,
        images: this.data.images.includes(img) ? this.data.images : [img].concat(this.data.images)
      });
      this.refresh()
    },
    tag(event) {
      const {
        name
      } = dataOf(event);
      this.setData({
        tags: this.data.tags.includes(name) ? this.data.tags.filter(tag => tag !== name) : this.data.tags.concat(name)
      });
      this.refresh()
    },
    publish() {
      if (this.publishing || this.data.uploading) return;
      if (!this.ensureAuth(() => this.publish())) return;
      const {
        title,
        body,
        img,
        tags,
        rid
      } = this.data;
      if (!title.trim()) return toast('写个标题吧');
      this.publishing = true;
      const id = store.uid('m');
      store.change(data => {
        data.posts.unshift({
          id,
          author: store.actor(),
          title: title.trim(),
          body: body.trim(),
          img,
          cover_key: this.coverKeys.get(img) || null,
          ratio: 1.25,
          tags,
          likes: 0,
          collects: 0,
          liked: false,
          collected: false,
          savedAs: null,
          familyRecipeId: rid || null,
          recipeId: null,
          comments: [],
          date: store.today(),
          dist: null
        })
      });
      navigate('post', {
        id
      }, true);
      toast('发好了，「发现」和「我的」里都能看到')
    }
  }
}
exports.favs = {
  initial: {
    tabs: favTabs,
    tab: favTabs[0]
  },
  start(query) {
    if (favTabs.includes(query.tab)) this.setData({
      tab: query.tab
    })
  },
  async sync() {
    await Promise.all([
      kitchenApi.syncRecipes(store),
      kitchenApi.syncDraft(store)
    ])
  },
  read(data, ctx = accountContext()) {
    const tab = this.data.tab
    const myName = ctx.me || store.actor()
    const posts = data.posts.filter(post => tab === favTabs[0] ? post.collected : (post.author === myName || (data.demo && post.author === store.seed.app.me)));
    return {
      columns: store.waterfall(posts),
      count: posts.length,
      recipes: data.recipes.filter(recipe => recipe.fav).map(recipe => store.recipeView(recipe))
    }
  },
  methods: {
    select(event) {
      this.setData({
        tab: dataOf(event).value
      });
      this.refresh()
    }
  }
}
exports.discoverEmpty = discoverEmpty
