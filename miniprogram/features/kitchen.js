const store = require('../model/store')
const {
  dataOf,
  navigate,
  toast
} = require('../shared/page')
const view = recipe => store.recipeView(recipe)
exports.index = {
  read(data) {
    const rows = store.dishes(),
      day = store.today();
    const recipes = data.recipes.map(view);
    const recent = store.arrangement(data.lastCompletedId);
    return {
      family: store.seed.app.familyName,
      day: store.dateText(day),
      week: store.weekday(day),
      todayMeals: data.arrangements.filter(arr => arr.completed && arr.date === day).sort((a, b) => store.seed.enums.mealTypes.indexOf(a.mealType) - store.seed.enums.mealTypes.indexOf(b.mealType)).map(store.arrView),
      last: recent && recent.completedAt === day ? store.arrView(recent) : null,
      mealType: data.mealType,
      rows,
      sum: store.summary(rows),
      sh: store.shopping(rows),
      veg: rows.length && !rows.some(row => row.cat === '素菜') ? recipes.filter(row => row.cat === '素菜' && !row.selected).sort((a, b) => a.mins - b.mins)[0] || null : null,
      quick: recipes.filter(row => !row.selected && row.mins <= 20).sort((a, b) => b.made - a.made),
      old: recipes.filter(row => row.last && row.source === 'family').sort((a, b) => b.ages - a.ages).slice(0, 3)
    }
  },
  methods: {
    random() {
      store.change(data => {
        const pool = data.recipes.slice(),
          chosen = [];
        ['荤菜', '素菜', '汤'].forEach(cat => {
          const candidates = pool.filter(recipe => recipe.cat === cat && !chosen.includes(recipe));
          if (candidates.length) chosen.push(candidates[Math.floor(Math.random() * candidates.length)])
        });
        while (chosen.length < Math.min(3, pool.length)) {
          const remaining = pool.filter(row => !chosen.includes(row));
          chosen.push(remaining[Math.floor(Math.random() * remaining.length)])
        }
        data.tonight = chosen.map(row => store.entry(row.id))
      });
      this.refresh()
    },
    clear() {
      store.change(data => {
        data.tonight = []
      });
      this.refresh()
    },
    hideLast() {
      store.change(data => {
        data.lastCompletedId = null
      });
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
  read(data) {
    const recipes = data.recipes.map(view),
      q = this.data.q.trim(),
      rows = store.dishes();
    const sections = store.seed.enums.cats.map(cat => {
      const list = recipes.filter(row => row.cat === cat);
      return {
        cat,
        list,
        avg: list.length ? Math.round(store.summary(list).total / list.length) : 0,
        selected: list.filter(row => row.selected).length
      }
    }).filter(group => group.list.length);
    return {
      sections,
      thumbs: rows.slice(0, 4),
      count: recipes.length,
      hits: q ? recipes.filter(row => (row.name + row.who + row.ingredientText).includes(q)) : [],
      sum: store.summary(rows),
      mealType: data.mealType
    }
  },
  methods: {
    search(event) {
      this.setData({
        q: event.detail.value,
        active: 0,
        anchor: ''
      });
      this.refresh()
    },
    clearSearch() {
      this.search({
        detail: {
          value: ''
        }
      })
    },
    jump(event) {
      const active = Number(dataOf(event).index);
      this.lockUntil = Date.now() + 300;
      this.setData({
        anchor: '',
        active
      }, () => this.setData({
        anchor: 'cat' + active
      }))
    },
    scroll() {
      if (Date.now() < (this.lockUntil || 0) || this.measuring) return;
      this.measuring = true;
      const query = wx.createSelectorQuery().in(this);
      query.select('#catalog').boundingClientRect();
      query.selectAll('.secGroup').boundingClientRect();
      query.exec(([box, groups]) => {
        this.measuring = false;
        if (!box || !groups || Date.now() < (this.lockUntil || 0)) return;
        let active = 0;
        groups.forEach((group, index) => {
          if (group.top <= box.top + 8) active = index
        });
        if (active !== this.data.active) this.setData({
          active
        })
      })
    },
    arrange() {
      if (this.data.sum.count) navigate('confirm');
      else toast('先点几道菜吧')
    }
  }
}
exports.recipe = {
  start() {
    this.setData({
      people: store.get().diners
    })
  },
  read(data) {
    const live = store.byId(this.query.id),
      arr = store.arrangement(this.query.arr),
      historical = !!(arr && arr.completed && arr.snapshot),
      dish = historical ? arr.snapshot.find(row => row.id === this.query.id) : live;
    const post = data.posts.find(item => item.savedAs === this.query.id);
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
      });
      this.refresh()
    },
    favorite() {
      const dish = store.byId(this.query.id);
      if (!dish) return;
      store.change(() => {
        dish.fav = !dish.fav
      });
      this.refresh();
      toast(dish.fav ? '收藏了，在「我的 · 收藏」里' : '已取消收藏')
    }
  }
}
