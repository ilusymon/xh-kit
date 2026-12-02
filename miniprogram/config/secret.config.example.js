// 复制为同目录的 secret.config.js，再填写当前环境的配置。
module.exports = {
  // Go 后端根地址，请求层会自动追加 /api/v1。
  API_BASE_URL: 'http://127.0.0.1:8080',
  IMAGE_BASE_URL: '',        // 图片 CDN 根地址
  LEGACY_IMAGE_BASE_URL: '', // 旧图片资源根地址
  POLL_INTERVAL: 5000,       // 轮询间隔，单位为毫秒
  DEBUG_OPEN_ID: '',         // 本地调试使用的 OpenID
}
