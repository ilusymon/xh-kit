const store = require('../model/store')
const {
  dataOf,
  toast,
  ask,
  navigate,
  accountContext
} = require('../shared/page')
const step = () => ({
  t: '',
  heat: '中火',
  min: 5,
  tip: ''
})
const blank = (name, who) => ({
  name: name || '',
  who: who || store.actor(),
  cat: '荤菜',
  level: '简单',
  base: 3,
  img: null,
  note: '',
  ingredients: [
    ['', '', 'g']
  ],
  steps: [step()]
})
const example = {
  name: '外婆的红烧茄子',
  who: '外婆',
  cat: '素菜',
  level: '简单',
  base: 3,
  img: 'qz',
  note: '茄子先腌后煎，不吸油。',
  ingredients: [
    ['长茄子', '2', '根'],
    ['蒜', '4', '瓣'],
    ['生抽', '2', '勺'],
    ['糖', '1', '小勺']
  ],
  steps: [{
    t: '茄子切条，撒盐腌出水，挤干。',
    heat: '备菜',
    min: 5,
    tip: ''
  }, {
    t: '少油把茄子煎软盛出。',
    heat: '中火',
    min: 6,
    tip: ''
  }, {
    t: '蒜末炒香，下茄子和酱汁翻匀收汁。',
    heat: '大火',
    min: 4,
    tip: '收汁时多翻几下，别糊底。'
  }]
}

function resolveMembers(data, currentWho) {
  const app = typeof getApp === 'function' ? getApp() : null
  const realMembers = app && app.account && Array.isArray(app.account.members) ? app.account.members : []
  const names = realMembers.length
    ? realMembers.map(m => m.display_name)
    : data.demo
      ? store.seed.members.map(m => m.name)
      : [store.actor()]
  if (currentWho && !names.includes(currentWho)) names.push(currentWho)
  return [...new Set(names.filter(Boolean))].map(name => store.avatar(name))
}

exports.edit = {
  start(query) {
    const orig = store.byId(query.id);
    this.form = orig ? store.clone(orig) : blank(query.name, query.who);
    this.setData({
      orig: orig ? {
        id: orig.id,
        name: orig.name
      } : null,
      heats: store.seed.enums.heats.map(label => ({
        label,
        color: store.colors[label][0],
        ink: store.colors[label][1],
        soft: store.colors[label][2]
      }))
    })
  },
  read(data, ctx = accountContext()) {
    const form = this.form || blank('', ctx.me);
    this.form = form;
    return {
      form,
      members: resolveMembers(data, form.who),
      preview: store.recipeView(form, form.base),
      written: form.steps.filter(item => item.t.trim()).length
    }
  },
  methods: {
    sample() {
      this.form = store.clone(example);
      this.refresh()
    },
    setPhoto(value, key) {
      this.form.img = value;
      this.form.cover_key = key || null;
      this.refresh()
    },
    field(event) {
      const {
        field
      } = dataOf(event);
      this.form[field] = event.detail.value;
      this.refresh()
    },
    choice(event) {
      const {
        field,
        value
      } = dataOf(event);
      this.form[field] = value;
      this.refresh()
    },
    adjust(event) {
      this.form.base = Math.max(1, Math.min(12, Number(this.form.base) + Number(dataOf(event).delta)));
      this.refresh()
    },
    ingredient(event) {
      const {
        index,
        col
      } = dataOf(event);
      this.form.ingredients[index][col] = event.detail.value;
      this.refresh()
    },
    stepField(event) {
      const {
        index,
        field,
        value
      } = dataOf(event);
      this.form.steps[index][field] = value == null ? event.detail.value : value;
      this.refresh()
    },
    minute(event) {
      const {
        index,
        delta
      } = dataOf(event), step = this.form.steps[index];
      step.min = Math.max(1, Math.min(240, (Number(step.min) || 1) + Number(delta)));
      this.refresh()
    },
    add(event) {
      const field = dataOf(event).field;
      this.form[field].push(field === 'steps' ? step() : ['', '', '']);
      this.refresh()
    },
    remove(event) {
      const {
        field,
        index
      } = dataOf(event);
      this.form[field].splice(index, 1);
      if (!this.form[field].length) this.form[field].push(field === 'steps' ? step() : ['', '', 'g']);
      this.refresh()
    },
    async saveRecipe() {
      if (this.saving || this.data.uploading) return;
      if (!this.ensureAuth(() => this.saveRecipe())) return;
      const form = store.clone(this.form),
        orig = this.data.orig;
      form.name = form.name.trim();
      if (!form.name) return toast('先给菜起个名字');
      if (store.get().recipes.some(row => row.name === form.name && row.id !== (orig && orig.id))) return toast('家里已经有同名的菜了');
      form.ingredients = form.ingredients.filter(row => row[0].trim()).map(row => row.map(value => String(value).trim()));
      form.steps = form.steps.filter(row => row.t.trim()).map(row => Object.assign(row, {
        t: row.t.trim(),
        min: Math.max(1, Math.round(Number(row.min) || 1))
      }));
      if (!form.ingredients.length) return toast('至少写一样用料');
      if (!form.steps.length) return toast('至少写一步做法');
      this.saving = true;
      try { await getApp().api.request({path: '/sessions/current'}) } catch (error) {
        this.saving = false
        return toast(error.message)
      }
      if (!orig) Object.assign(form, {
        id: store.uid('u'),
        source: 'family',
        from: '',
        createdBy: store.actor(),
        made: 0,
        last: null,
        fav: false
      });
      store.change(data => {
        const pos = data.recipes.findIndex(row => row.id === form.id);
        if (pos < 0) data.recipes.unshift(form);
        else data.recipes.splice(pos, 1, form)
      });
      toast(orig ? '改好了' : '存进家里菜谱 · ' + form.cat);
      navigate('recipe', {
        id: form.id
      }, true)
    },
    deleteRecipe() {
      const orig = this.data.orig;
      if (!orig) return;
      ask('删掉「' + orig.name + '」？', '它也会从尚未完成的安排里移除。', '删除', () => {
        store.removeRecipe(orig.id);
        navigate('recipes')
      })
    }
  }
}
