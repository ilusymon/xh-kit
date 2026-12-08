const store = require('../model/store')
const kitchenApi = require('../shared/kitchen-api')
const {
  dataOf,
  toast,
  ask,
  navigate,
  accountContext,
  handleHouseholdError
} = require('../shared/page')
const step = () => ({
  t: '',
  heat: '中火',
  min: 5,
  tip: ''
})
const blank = (name, who, specialtyUserId = '') => ({
  name: name || '',
  who: who || store.actor(),
  specialtyUserId: specialtyUserId || '',
  cat: '荤菜',
  level: '简单',
  base: 3,
  revision: 1,
  img: null,
  cover_key: null,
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
  cover_key: 'qz',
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
  if (realMembers.length) {
    const list = realMembers.map(m => Object.assign(store.avatar(m.display_name), {
      userId: String(m.user_id || '')
    }))
    if (currentWho && !list.some(item => item.name === currentWho)) {
      list.push(Object.assign(store.avatar(currentWho), { userId: '' }))
    }
    return list
  }
  const names = data.demo ? store.seed.members.map(m => m.name) : [store.actor()]
  if (currentWho && !names.includes(currentWho)) names.push(currentWho)
  return [...new Set(names.filter(Boolean))].map(name => Object.assign(store.avatar(name), { userId: '' }))
}

exports.edit = {
  initial: {
    conflict: false,
    saving: false
  },
  start(query) {
    const ctx = accountContext()
    const orig = query.id ? store.byId(query.id) : null
    this.dirty = false
    this.createSub = null
    this.createKey = ''
    this.form = orig ? store.clone(orig) : blank(query.name, query.who || ctx.me, ctx.userId)
    this.setData({
      conflict: false,
      orig: orig ? {
        id: orig.id,
        name: orig.name
      } : (query.id ? { id: String(query.id), name: '' } : null),
      heats: store.seed.enums.heats.map(label => ({
        label,
        color: store.colors[label][0],
        ink: store.colors[label][1],
        soft: store.colors[label][2]
      }))
    })
  },
  async sync() {
    if (!this.query || !this.query.id) return
    const fresh = await kitchenApi.fetchRecipeDetail(store, this.query.id)
    if (fresh && !this.dirty) {
      this.form = store.clone(fresh)
      this.setData({
        conflict: false,
        orig: { id: fresh.id, name: fresh.name }
      })
    }
  },
  read(data, ctx = accountContext()) {
    const form = this.form || blank('', ctx.me, ctx.userId)
    this.form = form
    return {
      form,
      members: resolveMembers(data, form.who),
      preview: store.recipeView(form, form.base),
      written: form.steps.filter(item => item.t.trim()).length
    }
  },
  methods: {
    markDirty() {
      this.dirty = true
      this.createSub = null
      this.createKey = ''
    },
    sample() {
      const ctx = accountContext()
      const sampleCopy = store.clone(example)
      const { members } = kitchenApi.getHouseholdContext()
      if (members.length && !members.some(m => m.display_name === sampleCopy.who)) {
        sampleCopy.who = ctx.me || members[0].display_name
        sampleCopy.specialtyUserId = ctx.userId || String(members[0].user_id || '')
      }
      this.markDirty()
      this.form = sampleCopy
      this.refresh()
    },
    setPhoto(value, key) {
      this.markDirty()
      this.form.img = value
      this.form.cover_key = key || (/^[\w-]+$/.test(value || '') ? value : null)
      this.refresh()
    },
    field(event) {
      const {
        field
      } = dataOf(event)
      this.markDirty()
      this.form[field] = event.detail.value
      this.refresh()
    },
    choice(event) {
      const {
        field,
        value,
        userId
      } = dataOf(event)
      this.markDirty()
      this.form[field] = value
      if (field === 'who') {
        this.form.specialtyUserId = userId ? String(userId) : ''
      }
      this.refresh()
    },
    adjust(event) {
      this.markDirty()
      this.form.base = Math.max(1, Math.min(12, Number(this.form.base) + Number(dataOf(event).delta)))
      this.refresh()
    },
    ingredient(event) {
      const {
        index,
        col
      } = dataOf(event)
      this.markDirty()
      this.form.ingredients[index][col] = event.detail.value
      this.refresh()
    },
    stepField(event) {
      const {
        index,
        field,
        value
      } = dataOf(event)
      this.markDirty()
      this.form.steps[index][field] = value == null ? event.detail.value : value
      this.refresh()
    },
    minute(event) {
      const {
        index,
        delta
      } = dataOf(event), target = this.form.steps[index]
      this.markDirty()
      target.min = Math.max(1, Math.min(240, (Number(target.min) || 1) + Number(delta)))
      this.refresh()
    },
    add(event) {
      const field = dataOf(event).field
      this.markDirty()
      this.form[field].push(field === 'steps' ? step() : ['', '', ''])
      this.refresh()
    },
    remove(event) {
      const {
        field,
        index
      } = dataOf(event)
      this.markDirty()
      this.form[field].splice(index, 1)
      if (!this.form[field].length) this.form[field].push(field === 'steps' ? step() : ['', '', 'g'])
      this.refresh()
    },
    async reloadLatest() {
      const orig = this.data.orig
      if (!orig || !orig.id) return
      try {
        const fresh = await kitchenApi.fetchRecipeDetail(store, orig.id)
        if (!fresh) return toast('这道菜已不存在')
        this.form = store.clone(fresh)
        this.dirty = false
        this.setData({
          conflict: false,
          orig: { id: fresh.id, name: fresh.name }
        })
        this.refresh()
        toast('已读取最新内容')
      } catch (error) {
        await handleHouseholdError(this, error)
        toast(error.details?.[0]?.issue || error.message)
      }
    },
    async saveRecipe() {
      if (this.saving || this.data.uploading) return
      if (!this.ensureAuth(() => this.saveRecipe())) return
      const form = store.clone(this.form)
      const orig = this.data.orig
      form.name = form.name.trim()
      if (!form.name) return toast('先给菜起个名字')
      form.ingredients = form.ingredients.filter(row => row[0].trim()).map(row => row.map(value => String(value).trim()))
      form.steps = form.steps.filter(row => row.t.trim()).map(row => Object.assign(row, {
        t: row.t.trim(),
        min: Math.max(1, Math.min(240, Math.round(Number(row.min) || 1)))
      }))
      if (!form.ingredients.length) return toast('至少写一样用料')
      if (!form.steps.length) return toast('至少写一步做法')

      const { api, hid, userId, members } = await kitchenApi.resolveKitchenContext(store)
      if (!api || !hid) {
        if (store.get().recipes.some(row => row.name === form.name && row.id !== (orig && orig.id))) return toast('家里已经有同名的菜了')
        if (!orig) Object.assign(form, {
          id: store.uid('u'),
          source: 'family',
          from: '',
          createdBy: store.actor(),
          made: 0,
          last: null,
          fav: false
        })
        store.change(data => {
          const pos = data.recipes.findIndex(row => row.id === form.id)
          if (pos < 0) data.recipes.unshift(form)
          else data.recipes.splice(pos, 1, form)
        })
        toast(orig ? '改好了' : '存进家里菜谱 · ' + form.cat)
        navigate('recipe', { id: form.id }, true)
        return
      }

      this.saving = true
      this.setData({ saving: true })
      try {
        const payload = kitchenApi.toServerRecipePayload(form, members, userId)
        if (!orig) {
          const snapKey = hid + ':' + userId + ':' + JSON.stringify(payload)
          if (!this.createSub || this.createKey !== snapKey) {
            this.createSub = api.createSubmission({
              path: `/households/${hid}/recipes`,
              method: 'POST',
              data: payload
            })
            this.createKey = snapKey
          }
          const { data: created } = await this.createSub.send()
          const createdId = String(created.id)
          await kitchenApi.fetchRecipeDetail(store, createdId).catch(() => {})
          this.dirty = false
          toast('存进家里菜谱 · ' + form.cat)
          navigate('recipe', { id: createdId }, true)
          return
        }

        const revision = Number(this.form.revision) || 1
        const res = await api.request({
          path: `/households/${hid}/recipes/${orig.id}`,
          method: 'PUT',
          data: Object.assign({ revision }, payload)
        })
        kitchenApi.upsertRecipes(store, [res.data], false)
        this.dirty = false
        this.setData({ conflict: false })
        toast('改好了')
        navigate('recipe', { id: String(orig.id) }, true)
      } catch (error) {
        await handleHouseholdError(this, error)
        if (error && error.code === 'REVISION_CONFLICT') {
          this.setData({ conflict: true })
          ask('内容已被家人修改', '这道菜刚被其他人改过了，是否重新读取最新内容后再编辑？', '重新读取', () => {
            this.reloadLatest()
          })
          return
        }
        toast(error.details?.[0]?.issue || error.message)
      } finally {
        this.saving = false
        this.setData({ saving: false })
      }
    },
    deleteRecipe() {
      const orig = this.data.orig
      if (!orig) return
      if (!this.ensureAuth(() => this.deleteRecipe())) return
      ask('删掉「' + orig.name + '」？', '它也会从尚未完成的安排里移除。', '删除', async () => {
        const { api, hid } = await kitchenApi.resolveKitchenContext(store)
        try {
          if (api && hid) {
            await api.request({ path: `/households/${hid}/recipes/${orig.id}`, method: 'DELETE' })
          }
          store.removeRecipe(orig.id)
          toast('已删掉')
          navigate('recipes')
        } catch (error) {
          await handleHouseholdError(this, error)
          toast(error.details?.[0]?.issue || error.message)
        }
      })
    }
  }
}
