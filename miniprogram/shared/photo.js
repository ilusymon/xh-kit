const maxBytes = 8 * 1024 * 1024
const call = (wx, method, options) => new Promise((resolve, reject) =>
  wx[method]({...options, success: resolve, fail: reject}))

async function choosePhoto(wx, api) {
  let result
  try {
    result = await call(wx, 'chooseMedia', {count: 1, mediaType: ['image'], sourceType: ['album', 'camera']})
  } catch (error) {
    if (/cancel/i.test(error.errMsg || '')) return null
    throw new Error('无法读取照片，请重新选择')
  }
  const file = result.tempFiles[0]
  if (!file || !file.size || file.size > maxBytes) throw new Error('请选择 8 MiB 以内的图片')
  const info = await call(wx, 'getImageInfo', {src: file.tempFilePath}).catch(() => { throw new Error('无法识别图片格式') })
  const mime_type = {jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', webp: 'image/webp'}[info.type]
  if (!mime_type) throw new Error('请选择 JPEG、PNG 或 WebP 图片')
  const {data: grant} = await api.request({path: '/images', method: 'POST', data: {mime_type, size: file.size}})
  const sent = await call(wx, 'uploadFile', {url: grant.upload_url, filePath: file.tempFilePath,
    name: 'file', formData: {key: grant.object_key, token: grant.upload_token}})
    .catch(() => { throw new Error('图片上传中断，请检查网络后重选') })
  if (sent.statusCode !== 200) throw new Error('存储服务拒绝上传，请重新选图（' + sent.statusCode + '）')
  const {data} = await api.request({path: '/images/' + grant.id + '/completion', method: 'PUT'})
  if (data.object_key !== grant.object_key || !/^https:\/\//.test(data.read_url)) throw new Error('图片地址无效，请重试')
  if (info.width > 0 && info.height > 0) return {...data, ratio: info.height / info.width}
  return data
}

module.exports = {choosePhoto}
