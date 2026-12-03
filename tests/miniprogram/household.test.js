const test = require('node:test')
const assert = require('node:assert/strict')
const {refreshHousehold} = require('../../miniprogram/shared/household')

test('两页同名称呼按 ID 展示，仅当前账号标为我', async t => {
  const seen = []
  global.getApp = () => ({api: {
    cacheKey: () => 'test',
    getSession: () => ({user_id: '22'}),
    async request({path, data}) {
      seen.push(path)
      if (path === '/households') return {data: {items: [{id: '7',name: '厨房'}],next_cursor: null}}
      if (path === '/households/current') return {data: {id: '7', name: '厨房'}}
      return {data: {items: [{user_id: data.cursor ? '22' : '21', display_name: '小林', cooking_bio: ''}], next_cursor: data.cursor ? null : 'next'}}
    }
  }})
  t.after(() => {delete global.getApp})
  const page = {data: {}, setData(values) {Object.assign(this.data, values)}}
  await refreshHousehold.call(page)
  assert.deepEqual(page.data.members.map(m => [m.user_id, m.self]), [['21',false],['22',true]])
  assert.equal(seen.length, 4)
})
