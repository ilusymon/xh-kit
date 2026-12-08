const test = require('node:test')
const assert = require('node:assert/strict')
const createPage = require('../shared/page')
const social = require('../features/social')
const store = require('../model/store')

function page(name, query = {}) {
  const definition = createPage(name, social[name])
  return {
    ...definition, data: structuredClone(definition.data), query,
    setData(values) { Object.assign(this.data, values) }
  }
}
const event = dataset => ({ currentTarget: { dataset } })
const row = (id, extra) => ({
  id, author_id: '2', author: '同名', title: '午餐', body: '',
  cover_url: 'https://cdn.example/photo', cover_ratio: 1.5, published_at: '2026-12-08T01:00:00Z',
  channels: ['家常菜'], likes: 0, comments: 0, favorites: 0, ...extra
})

function mockApp(t, session, request) {
  const api = { getSession: () => session, request }
  global.getApp = () => ({ ready: Promise.resolve(), api, account: { household: session ? { id: '7', name: '家' } : null } })
  const scope = store.getScope()
  store.setScope(session ? 'notes-test.household.7' : store.GUEST_SCOPE)
  global.wx = { showToast: () => { } }
  t.after(() => { delete global.getApp; delete global.wx; store.setScope(scope) })
  return api
}

test('访客用真实推荐流，下一页失败复用游标，定位被拒后可返回推荐', async t => {
  const calls = []
  let fail = true
  mockApp(t, null, async req => {
    calls.push(req)
    assert.equal(req.auth, false)
    if (req.data.cursor && fail) { fail = false; throw new Error('断网') }
    const second = Boolean(req.data.cursor)
    return { data: { items: [row(second ? '10' : '11')], next_cursor: second ? null : 'page2' } }
  })
  global.wx.getLocation = ({ fail }) => fail()
  const discover = page('discover')
  await discover.onShow()
  assert.equal(discover.data.count, 1)
  assert.equal(discover.data.columns[0][0].ratio, 1.5)
  await discover.moreNotes()
  assert.equal(discover.data.count, 1)
  assert.equal(discover.data.feedError, '断网')
  await discover.moreNotes()
  assert.equal(discover.data.count, 2)
  await discover.choose(event({ field: 'channel', value: '主食' }))
  assert.deepEqual(calls.at(-1).data, { feed: 'recommended', channel: '主食' })
  await discover.choose(event({ field: 'tab', value: '附近' }))
  assert.match(discover.data.feedError, /获取位置/)
  assert.equal(discover.data.count, 0)
  await discover.goRecommend()
  assert.equal(discover.data.count, 1)
  assert.equal(discover.data.feedError, '')
})

test('餐后晒菜保留修改、过滤归档附件并复用超时提交，定位拒绝仍可发布', async t => {
  const api = mockApp(t, { user_id: '1' }, async req => {
    if (req.path.endsWith('/recipes')) return { data: { items: [], next_cursor: null } }
    assert.equal(req.path, '/households/7/meals/30')
    return {
      data: {
        id: '30', status: 'completed', service_date: '2026-12-08', dishes: [{
          recipe_id: '4', recipe: { id: '4', name: '蛋炒饭', category: '主食', base_servings: 2, cover_url: 'https://cdn.example/egg', cover_key: 'xh/photos/egg', ingredients: [], steps: [] }
        }]
      }
    }
  })
  let submissions = 0, attempts = 0, draft, redirect
  api.createSubmission = options => {
    submissions++; draft = options
    return {
      async send() {
        if (++attempts === 1) throw new Error('超时')
        return { data: { id: '9007199254740993' } }
      }
    }
  }
  global.wx.getLocation = ({ fail }) => fail()
  global.wx.getImageInfo = ({ success }) => success({ width: 400, height: 600 })
  global.wx.redirectTo = ({ url }) => { redirect = url }
  const form = page('publish', { arr: '30' })
  await form.onShow()
  assert.equal(form.data.rid, '')
  assert.match(form.data.body, /蛋炒饭/)
  form.type({ ...event({ field: 'title' }), detail: { value: '改过的标题' } })
  await form.toggleLocation()
  await form.publish()
  assert.equal(form.data.title, '改过的标题')
  await form.publish()
  assert.equal(submissions, 1)
  assert.equal(attempts, 2)
  assert.equal(draft.path, '/households/7/notes')
  assert.deepEqual(draft.data, { title: '改过的标题', body: '蛋炒饭，今天都做完啦。', cover_key: 'xh/photos/egg', cover_ratio: 1.5, channels: ['家常菜'], meal_id: '30' })
  assert.equal(redirect, '/pages/post/post?id=9007199254740993')
})

test('详情按用户 ID 互动，保留失败评论，回列表刷新同一张卡片', async t => {
  let liked = false, attempts = 0, submissions = 0
  const api = mockApp(t, { user_id: '1' }, async req => {
    let result
    if (req.path === '/notes/11/like') { liked = req.data.enabled; result = row('11', { liked, likes: +liked }) }
    else if (req.path === '/notes/11/comments') result = { items: attempts > 1 ? [{ id: '20', author_id: '1', author: '同名', body: '做了', created_at: '2026-12-08T01:00:00Z' }] : [], next_cursor: null }
    else if (req.path === '/notes/11') result = row('11', { liked, likes: +liked })
    else if (req.path === '/notes') result = { items: [row('11', { liked, likes: +liked })], next_cursor: null }
    else throw new Error(req.path)
    return { data: result }
  })
  api.createSubmission = options => {
    assert.deepEqual(options, { path: '/notes/11/comments', data: { body: '做了' } })
    submissions++
    return { async send() { if (++attempts === 1) throw new Error('超时'); return { data: { id: '20' } } } }
  }
  const discover = page('discover'), detail = page('post', { id: '11' })
  await discover.onShow()
  await discover.like(event({ id: '11' }))
  await detail.onShow()
  assert.equal(detail.data.post.liked, true)
  assert.equal(detail.data.post.self, false)
  await detail.like(event({ id: '11' }))
  await discover.onShow()
  assert.equal(discover.data.columns[0][0].liked, false)
  assert.equal(discover.data.columns[0][0].likes, 0)
  detail.typeComment({ detail: { value: '做了' } })
  await detail.send()
  assert.equal(detail.data.comment, '做了')
  await detail.send()
  assert.equal(detail.data.comment, '')
  assert.equal(submissions, 1)
  assert.equal(detail.data.post.commentCount, 1)
  assert.equal(detail.data.post.comments[0].self, true)
  assert.equal(detail.data.post.comments[0].isAuthor, false)
})

test('个人内容三个标签分别按当前用户读取，菜谱收藏保持当前厨房范围', async t => {
  const collection = { id: '78', name: '炖蛋', base_servings: 2, favorited: true, ingredients: [], steps: [] }
  mockApp(t, { user_id: '1' }, async ({ path, data }) => {
    if (path === '/households/7/recipes') {
      assert.equal(data.favorited, 'true')
      return { data: { items: [collection], next_cursor: null } }
    }
    assert.equal(path, '/notes')
    assert.ok(['favorites', 'mine'].includes(data.feed))
    const items = data.feed === 'favorites' ? [row('10', { favorited: true })] : [row('11', { author_id: '1' })]
    return { data: { items, next_cursor: null } }
  })
  const favs = page('favs')
  await favs.onShow()
  assert.equal(favs.data.columns[0][0].id, '10')
  await favs.select(event({ value: '收藏的菜谱' }))
  assert.deepEqual(favs.data.recipes.map(r => r.id), ['78'])
  await favs.select(event({ value: '我的笔记' }))
  assert.equal(favs.data.columns[0][0].self, true)
  assert.equal(favs.data.columns[0][0].id, '11')
})
