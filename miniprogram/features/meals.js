const store = require('../model/store')
const {
  dataOf,
  navigate,
  ask,
  toast
} = require('../shared/page')
const candidates = entries => store.get().recipes.filter(recipe => !entries.some(entry => entry.id === recipe.id))
const preview = () => toast('当前为本地演示，不会真的发出去')
const activeArrangement = page => store.arrangement(page.query.id)

exports.confirm = {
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
    date(event) {
      store.change(data => {
        data.mealDate = dataOf(event).date
      });
      this.refresh()
    },
    addDish() {
      if (!this.ensureAuth(() => this.addDish())) return;
      this.openPick(candidates(store.get().tonight), id => {
        store.change(data => store.toggle(data.tonight, id));
        this.refresh();
        toast('加上了')
      })
    },
    submit() {
      if (!this.ensureAuth(() => this.submit())) return;
      const id = store.confirm();
      if (id) navigate('success', {
        id
      }, true)
    }
  }
}
exports.success = {
  read() {
    const arr = activeArrangement(this);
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
  read(data) {
    const selected = this.data.selected,
      dates = [...new Set(data.arrangements.map(arr => arr.date))].sort()
    return {
      groups: dates.map(date => {
        const meals = data.arrangements.filter(arr => arr.date === date).sort((left, right) => store.seed.enums.mealTypes.indexOf(left.mealType) - store.seed.enums.mealTypes.indexOf(right.mealType)).map(arr => Object.assign(store.arrView(arr), {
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
      } = dataOf(event), ids = date ? this.data.groups.find(group => group.date === date).meals.map(arr => arr.id) : [id]
      const list = this.data.selected;
      this.setData({
        selected: ids.every(key => list.includes(key)) ? list.filter(key => !ids.includes(key)) : [...new Set(list.concat(ids))]
      });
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
  read(data) {
    const source = activeArrangement(this);
    if (!source) return {
      arr: null
    }
    const arr = store.arrView(source);
    return {
      arr,
      selected: arr.rows.find(row => row.id === this.selectedId) || arr.rows[0] || null,
      sh: store.shopping(arr.rows),
      cookCount: data.cookCount
    }
  },
  methods: {
    select(event) {
      this.selectedId = dataOf(event).id;
      this.refresh()
    },
    changeDish(event) {
      if (!this.ensureAuth(() => this.changeDish(event))) return;
      const arr = activeArrangement(this),
        previous = dataOf(event).id;
      if (!arr || arr.completed) return
      this.openPick(candidates(arr.dishIds), id => {
        store.change(() => {
          const index = arr.dishIds.findIndex(item => item.id === previous);
          if (index >= 0) arr.dishIds.splice(index, 1, store.entry(id));
          else arr.dishIds.push(store.entry(id))
        });
        this.selectedId = id;
        this.refresh();
        toast(previous ? '换好了' : '加上了')
      }, previous ? '换一道菜' : '挑一道菜')
    },
    finish() {
      if (!this.ensureAuth(() => this.finish())) return;
      const arr = this.data.arr,
        left = this.data.sh.left;
      if (!arr || arr.completed) return toast('这顿已经吃完啦')
      ask(`${arr.mealType}这 ${arr.count} 道都做完了？`, `${arr.names}的「做过次数」都会 +1。` + (left ? `\n（这份的买菜清单还有 ${left} 样没勾）` : ''), '完成', () => {
        if (store.complete(arr.id)) {
          this.refresh();
          this.setData({
            sheet: 'record'
          })
        }
      })
    },
    closeRecord() {
      this.closeSheet();
      navigate('index')
    },
    publish() {
      this.closeSheet();
      navigate('publish', {
        arr: this.query.id,
        from: 'order'
      })
    },
    preview
  }
}
exports.shop = {
  initial: {
    extra: '',
    showPantry: false
  },
  read(data) {
    const ids = (this.query.arr || '').split(',').filter(Boolean),
      arrs = ids.map(store.arrangement).filter(Boolean)
    const rows = ids.length ? arrs.reduce((all, arr) => all.concat(store.dishes(arr)), []) : store.dishes()
    const sh = store.shopping(rows);
    sh.groups.forEach(group => {
      group.left = group.rows.filter(row => !row.bought).length
    })
    const pending = sh.need.concat(sh.extras).filter(row => !row.bought)
    return {
      sh,
      rows,
      diners: data.diners,
      names: store.summary(rows).names,
      pending: pending.slice(0, 8),
      today: store.dateText(store.today()),
      shareTitle: pending.length ? '还要买 ' + pending.length + ' 样：' + pending.slice(0, 3).map(row => row.name).join('、') + (pending.length > 3 ? '…' : '') : '要买的都买齐了',
      source: arrs.length > 1 ? `来自 ${arrs.length} 餐` : arrs.length ? `${store.dayText(arrs[0].date)} · ${arrs[0].mealType}` : '正在挑的这一餐',
      returnLabel: ids.length > 1 ? '回安排列表' : ids.length ? '回清单' : '继续点菜'
    }
  },
  methods: {
    adjust(event) {
      if (!this.ensureAuth()) return;
      store.change(data => {
        data.diners = Math.min(12, Math.max(1, data.diners + Number(dataOf(event).delta)))
      });
      this.refresh()
    },
    check(event) {
      if (!this.ensureAuth()) return;
      const {
        key
      } = dataOf(event);
      store.change(data => {
        data.bought[key] = !data.bought[key]
      });
      this.refresh()
    },
    pantry(event) {
      if (!this.ensureAuth()) return;
      const {
        name
      } = dataOf(event);
      store.change(data => {
        data.pantry = data.pantry.includes(name) ? data.pantry.filter(item => item !== name) : data.pantry.concat(name)
      });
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
    addExtra() {
      if (!this.ensureAuth(() => this.addExtra())) return;
      const name = this.data.extra.trim();
      if (!name) return;
      if (this.data.sh.extras.concat(this.data.sh.need).some(row => row.name === name)) return toast('清单里已经有了');
      store.change(data => {
        data.extras.push(name)
      });
      this.setData({
        extra: ''
      });
      this.refresh();
      toast('加上了 ' + name)
    },
    removeExtra(event) {
      if (!this.ensureAuth()) return;
      const {
        name
      } = dataOf(event);
      store.change(data => {
        data.extras = data.extras.filter(item => item !== name);
        delete data.bought['+' + name]
      });
      this.refresh()
    },
    returnTo() {
      const arr = this.query.arr;
      if (!arr) navigate('recipes');
      else {
        const page = arr.includes(',') ? 'schedule' : 'menu',
          stack = getCurrentPages(),
          previous = stack[stack.length - 2];
        if (previous && previous.route === 'pages/' + page + '/' + page && (page !== 'menu' || previous.options.id === arr)) wx.navigateBack();
        else navigate(page, {
          id: arr
        }, true)
      }
    },
    share() {
      if (!this.ensureAuth()) return;
      this.setData({
        sheet: 'share'
      })
    },
    send() {
      this.closeSheet();
      preview()
    }
  }
}
