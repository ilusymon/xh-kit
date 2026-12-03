const test = require('node:test')
const assert = require('node:assert/strict')
const {choosePhoto} = require('../../miniprogram/shared/photo')

test('选图只返回已核对的远程键与地址，失败可重选', async () => {
  let size = 9000000, type = 'png', statusCode = 200
  const calls = []
  const platform = {
    chooseMedia: ({success}) => success({tempFiles: [{tempFilePath: 'wxfile://local', size}]}),
    getImageInfo: ({success}) => success({type}),
    uploadFile(req) {
      assert.equal(req.filePath, 'wxfile://local')
      assert.deepEqual(req.formData, {key: 'xh/photos/k', token: 'signed'})
      req.success({statusCode})
    }
  }
  const photo = {object_key: 'xh/photos/k', read_url: 'https://cdn.example/xh/photos/k'}
  const api = {async request(req) {
    calls.push(req.path)
    return {data: req.method === 'POST' ? {id:'3', upload_url:'https://up.example', object_key:photo.object_key,upload_token:'signed'} : photo}
  }}
  await assert.rejects(choosePhoto(platform, api), /8 MiB/)
  size = 128; type = 'gif'
  await assert.rejects(choosePhoto(platform, api), /JPEG/)
  assert.deepEqual(calls, [])
  type = 'png'; statusCode = 403
  await assert.rejects(choosePhoto(platform, api), /403/)
  assert.deepEqual(calls, ['/images'])
  statusCode = 200
  assert.deepEqual(await choosePhoto(platform, api), photo)
  assert.deepEqual(calls.slice(1), ['/images', '/images/3/completion'])
})
