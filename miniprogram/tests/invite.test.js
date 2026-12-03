const test = require('node:test')
const assert = require('node:assert/strict')
const share = require('../shared/invite')

test('家庭分享卡冷启动后等待登录，仅在确认后加入原邀请', async t => {
  const token = 'X'.repeat(43)
  const card = {household_id: '7', household_name: '晚饭之家', inviter_name: '阿青', token}
  const page = {data: {household: {id: '7'}}, setData(update) { Object.assign(this.data, update) }}
  const requests = []
  let finishLogin, route
  const app = {ready: new Promise(resolve => { finishLogin = resolve }), api: {
    cacheKey: () => 'test.21',
    async request(req) {
      requests.push(req)
      return {data: req.path === '/invites/' + token + '/memberships' ? {household_id: '7'} : card}
    }
  }}
  global.getApp = () => app
  global.wx = {reLaunch: options => {route = options.url}}
  let invitePage
  global.Page = definition => {invitePage = {...definition, data: {...definition.data}, setData: page.setData}}
  t.after(() => {delete global.getApp; delete global.wx; delete global.Page})
  await share.invite.call(page)
  const link = share.onShareAppMessage.call(page, {from: 'button'})
  assert.equal(link.title, '阿青邀请你加入「晚饭之家」')
  assert.equal(link.path, '/pages/invite/invite?token=' + token)
  require('../pages/invite/invite')
  invitePage.onLoad({token: link.path.split('=')[1]})
  assert.deepEqual(requests.map(req => req.path), ['/households/7/invites'])
  finishLogin()
  await new Promise(resolve => setImmediate(resolve))
  assert.equal(invitePage.data.invitation.household_id, '7')
  assert.deepEqual(requests[1], {path: '/invites/' + token})
  assert.equal(requests.length, 2)
  invitePage.inputName({detail: {value: '家人'}})
  await invitePage.join()
  assert.deepEqual(requests[2], {path: '/invites/' + token + '/memberships',method: 'POST',data: {display_name: '家人'}})
  assert.equal(route, '/pages/family/family')
})
