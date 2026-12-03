const seed = require('./seed')
let key = 'xinghe.local.v1.guest'
const clone = value => JSON.parse(JSON.stringify(value))
const colors = {
  '大火': ['#EE5A1F', '#C9430E', '#FDE9E0'],
  '中火': ['#E9A419', '#9A6A00', '#FCF1D6'],
  '小火': ['#3A78E8', '#2A62C9', '#E3ECFC'],
  '备菜': ['#B9C0B8', '#5E665F', '#ECEFEA']
}
const iso = date => [date.getFullYear(), date.getMonth() + 1, date.getDate()].map(num => String(num).padStart(2, '0')).join('-')
const today = () => iso(new Date())
const parse = day => new Date(...day.split('-').map((part, index) => Number(part) - (index === 1 ? 1 : 0)))
const offset = (day, num) => {
  const date = parse(day);
  date.setDate(date.getDate() + num);
  return iso(date)
}
const age = day => Math.round((parse(today()) - parse(day)) / 86400000)
const dateText = day => day ? `${+day.slice(5,7)}月${+day.slice(8)}日` : ''
const dayText = day => ({
  0: '今天',
  1: '昨天',
  '-1': '明天',
  '-2': '后天'
})[age(day)] || dateText(day)
const weekday = day => '周' + '日一二三四五六' [parse(day).getDay()]
const uid = prefix => prefix + Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
const avatar = name => ({
  name,
  initial: (name || '家').slice(-1),
  color: (seed.members.find(member => member.name === name) || seed.externalAuthors[name] || {}).color || '#687069'
})
const image = img => img ? (/^[\w-]+$/.test(img) ? '/images/dishes/' + img + '.jpg' : img) : ''
const mins = recipe => recipe.steps.reduce((sum, step) => sum + (Number(step.min) || 0), 0)
const half = value => {
  const rounded = Math.round(value * 2) / 2;
  return Number.isInteger(rounded) ? String(rounded) : (Math.floor(rounded) || '') + '½'
}
const numeric = value => String(value).trim() !== '' && String(Number(value)) === String(value).trim() && Number.isFinite(Number(value))
const scale = (amount, base, people) => {
  if (!numeric(amount)) return amount;
  const value = Number(amount) * people / (base || 1);
  return value >= 10 ? String(Math.round(value)) : half(value)
}
let state

function initial() {
  const data = clone(seed),
    now = today(),
    shift = day => offset(now, Math.round((parse(day) - parse(seed.defaults.mealDate)) / 86400000))
  data.recipes.forEach(recipe => {
    if (recipe.last) recipe.last = shift(recipe.last)
  })
  data.posts.forEach(post => {
    post.date = shift(post.date);
    post.comments.forEach(comment => {
      comment.date = shift(comment.date)
    })
  })
  data.arrangements.forEach(arr => {
    arr.date = arr.id === 'a0' ? offset(now, -1) : arr.id === 'a3' ? offset(now, 1) : shift(arr.date);
    arr.createdAt = arr.id === 'a0' ? arr.date : now;
    if (arr.completed) {
      arr.completedAt = arr.date;
      arr.snapshot = clone(arr.dishIds.map(entry => data.recipes.find(recipe => recipe.id === entry.id)))
    }
  })
  return Object.assign({}, data.defaults, {
    mealDate: now,
    recipes: data.recipes,
    posts: data.posts,
    arrangements: data.arrangements,
    tonight: [],
    extras: [],
    bought: {},
    lastCompletedId: null
  })
}

function get() {
  if (!state) {
    try {
      state = wx.getStorageSync(key)
    } catch (error) {}
    if (!state || !Array.isArray(state.recipes)) {
      state = initial();
      save()
    }
  }
  if (state.mealDate < today()) {
    state.mealDate = today();
    save()
  }
  return state
}

function save() {
  try {
    wx.setStorageSync(key, state)
  } catch (error) {
    wx.showToast({
      title: '本地空间不足，改动未保存',
      icon: 'none'
    })
  }
}

function change(action) {
  const result = action(get());
  save();
  return result
}

function reset() {
  state = initial();
  save()
}
const byId = id => get().recipes.find(recipe => recipe.id === id)
const arrangement = id => get().arrangements.find(arr => arr.id === id)
const entry = id => ({
  id,
  by: seed.app.me
})

function toggle(list, id) {
  const index = list.findIndex(dish => dish.id === id);
  if (index >= 0) list.splice(index, 1);
  else if (byId(id)) list.push(entry(id))
}

function recipeView(recipe, people) {
  if (!recipe) return null
  return Object.assign({}, recipe, {
    pic: image(recipe.img),
    initial: recipe.name.slice(0, 1),
    author: avatar(recipe.who),
    mins: mins(recipe),
    selected: get().tonight.some(dish => dish.id === recipe.id),
    lastText: dateText(recipe.last),
    ages: recipe.last ? age(recipe.last) : 0,
    steps: recipe.steps.map((step, index) => Object.assign({}, step, {
      num: index + 1,
      color: colors[step.heat][0],
      ink: colors[step.heat][1],
      soft: colors[step.heat][2]
    })),
    materials: recipe.ingredients.map(([name, amount, unit]) => ({
      name,
      amount: scale(amount, recipe.base, people || get().diners),
      unit
    })),
    ingredientText: recipe.ingredients.map(row => row[0]).join(' · ')
  })
}

function dishes(arr) {
  return (arr ? arr.dishIds : get().tonight).map((item, index) => {
    const recipe = arr && arr.completed && arr.snapshot ? arr.snapshot[index] : byId(item.id);
    return recipe && Object.assign(recipeView(recipe), {
      by: item.by,
      picker: avatar(item.by)
    })
  }).filter(Boolean)
}

function summary(rows) {
  return {
    count: rows.length,
    total: rows.reduce((sum, row) => sum + row.mins, 0),
    steps: rows.reduce((sum, row) => sum + row.steps.length, 0),
    names: rows.map(row => row.name).join('、')
  }
}

function arrView(arr) {
  const rows = dishes(arr);
  return Object.assign({}, arr, summary(rows), {
    rows,
    day: dayText(arr.date),
    dateText: dateText(arr.date),
    initial: arr.mealType.slice(0, 1)
  })
}

function confirm() {
  return change(data => {
    if (!data.tonight.length) return null;
    const arr = {
      id: uid('a'),
      mealType: data.mealType,
      date: data.mealDate,
      createdAt: today(),
      completed: false,
      completedAt: null,
      dishIds: clone(data.tonight)
    };
    data.arrangements.push(arr);
    data.tonight = [];
    data.mealType = '晚餐';
    data.mealDate = today();
    return arr.id
  })
}

function complete(id) {
  return change(data => {
    const arr = arrangement(id);
    if (!arr || arr.completed || !arr.dishIds.length) return false;
    arr.snapshot = clone(arr.dishIds.map(dish => byId(dish.id)));
    arr.completed = true;
    arr.completedAt = today();
    data.cookCount++;
    data.lastCompletedId = id;
    arr.dishIds.forEach(dish => {
      const recipe = byId(dish.id);
      recipe.made++;
      recipe.last = today()
    });
    return true
  })
}

function removeRecipe(id) {
  change(data => {
    data.recipes = data.recipes.filter(recipe => recipe.id !== id);
    data.tonight = data.tonight.filter(dish => dish.id !== id);
    data.arrangements.filter(arr => !arr.completed).forEach(arr => {
      arr.dishIds = arr.dishIds.filter(dish => dish.id !== id)
    });
    data.posts.forEach(post => {
      if (post.savedAs === id) post.savedAs = null;
      if (post.familyRecipeId === id) post.familyRecipeId = null
    })
  })
}
const fixed = {
  '虾皮': '主食干货',
  '枸杞': '主食干货',
  '八角': '主食干货',
  '干辣椒': '主食干货',
  '白芝麻': '主食干货',
  '海带': '主食干货',
  '紫菜': '主食干货',
  '细面': '主食干货',
  '面粉': '主食干货',
  '馄饨皮': '主食干货',
  '隔夜米饭': '主食干货',
  '米饭': '主食干货',
  '猪油': '调料',
  '郫县豆瓣': '调料',
  '蒸鱼豉油': '调料',
  '花椒粉': '调料',
  '可乐': '其他',
  '葱花': '蔬菜豆制品'
}
const category = name => fixed[name] || (/油|酱|醋|盐|糖|抽|酒|粉|豉/.test(name) ? '调料' : /肉|排|翅|鱼|鸡|鸭|蛋|虾仁|牛|羊/.test(name) ? '肉禽蛋' : /葱|姜|蒜|菜|瓜|椒|茄|豆腐|土豆|萝卜|菇|花|笋|芹/.test(name) ? '蔬菜豆制品' : '其他')

function shopping(rows) {
  const data = get(),
    merged = new Map();
  rows.forEach(recipe => recipe.ingredients.forEach(([raw, amount, unit]) => {
    const name = raw.trim();
    if (!name || ['水', '温水', '热水', '清水', '开水'].includes(name)) return;
    const item = merged.get(name) || {
      name,
      key: name,
      cat: category(name),
      quantities: new Map(),
      text: '',
      from: []
    };
    if (numeric(amount)) item.quantities.set(unit, (item.quantities.get(unit) || 0) + Number(amount) * data.diners / recipe.base);
    else if (!item.text) item.text = amount;
    if (!item.from.includes(recipe.name)) item.from.push(recipe.name);
    merged.set(name, item)
  }));
  const all = Array.from(merged.values(), item => {
    const amounts = Array.from(item.quantities, ([unit, value]) => {
      const amount = ['g', '克', 'ml', '毫升'].includes(unit) ? (value >= 100 ? Math.round(value / 10) * 10 : Math.max(5, Math.ceil(value / 5) * 5)) : ['个', '根', '条', '只', '颗', '瓣', '片', '盒', '把', '块', '小把', '张', '小片', '袋'].includes(unit) ? Math.max(1, Math.round(value)) : half(value);
      return amount + (unit ? ' ' + unit : '')
    });
    return {
      name: item.name,
      key: item.key,
      cat: item.cat,
      amt: amounts.length ? (item.cat === '调料' ? '用 ' : '') + amounts.join(' + ') : item.text || '适量',
      from: item.from.join(' · '),
      pantry: data.pantry.includes(item.name),
      bought: data.bought[item.key] === true
    }
  });
  const need = all.filter(row => !row.pantry),
    pantry = all.filter(row => row.pantry),
    extras = data.extras.map(name => ({
      name,
      key: '+' + name,
      bought: data.bought['+' + name] === true
    }));
  const total = need.length + extras.length,
    done = need.concat(extras).filter(row => row.bought).length;
  return {
    need,
    pantry,
    extras,
    total,
    done,
    left: total - done,
    groups: seed.enums.shopCats.map(name => ({
      name,
      rows: need.filter(row => row.cat === name)
    })).filter(group => group.rows.length)
  }
}
const attached = post => byId(post.familyRecipeId) || byId(post.savedAs) || seed.discoverRecipes.find(recipe => recipe.id === post.recipeId)

function postView(post) {
  const recipe = attached(post);
  return Object.assign({}, post, {
    pic: image(post.img),
    family: seed.members.some(member => member.name === post.author),
    user: avatar(post.author),
    recipe: recipeView(recipe),
    dateText: dateText(post.date),
    heroHeight: Math.min(940, 750 * post.ratio),
    likesText: post.likes >= 10000 ? (post.likes / 10000).toFixed(1) + '万' : String(post.likes),
    comments: post.comments.map(comment => Object.assign({}, comment, {
      user: avatar(comment.who),
      day: comment.date === today() ? '刚刚' : dateText(comment.date)
    }))
  })
}

function waterfall(posts) {
  const columns = [
      [],
      []
    ],
    heights = [0, 0];
  posts.forEach(post => {
    const index = heights[0] <= heights[1] ? 0 : 1;
    const card = postView(post);
    columns[index].push(card);
    heights[index] += 167 * post.ratio + 80
  });
  return columns
}
module.exports = {
  setScope(scope) {
    if (key !== scope) {
      key = scope
      state = undefined
    }
  },
  seed,
  clone,
  colors,
  today,
  offset,
  age,
  dateText,
  dayText,
  weekday,
  uid,
  avatar,
  image,
  mins,
  scale,
  get,
  save,
  change,
  reset,
  byId,
  arrangement,
  entry,
  toggle,
  recipeView,
  dishes,
  summary,
  arrView,
  confirm,
  complete,
  removeRecipe,
  shopping,
  attached,
  postView,
  waterfall
}
