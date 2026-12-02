const { createDemo } = require('./mock')

Page({
  data: {
    enabled: false, state: 'loading', scenario: 'success', name: '', message: '',
    scenarios: [
      { value: 'success', label: '成功' },
      { value: 'timeout', label: '首次超时' },
      { value: 'expired', label: '登录失效' }
    ]
  },

  async onLoad() {
    if (wx.getAccountInfoSync().miniProgram.envVersion !== 'develop') {
      wx.switchTab({ url: '/pages/index/index' })
      return
    }
    this.demo = createDemo(wx, () => this.data.scenario)
    this.setData({ enabled: true })
    await this.loadRecipes()
  },

  async loadRecipes() {
    this.setData({ state: 'loading', message: '正在加载菜谱…' })
    try {
      const { data } = await this.demo.client.request({ path: '/households/7/recipes' })
      this.setData({ state: 'ready', message: '已加载 ' + data.items.length + ' 道测试菜谱' })
    } catch (error) {
      this.setData({ state: 'loadError', message: error.message })
    }
  },

  changeScenario(event) {
    this.setData({ scenario: event.currentTarget.dataset.value })
  },

  editName(event) {
    // 修改输入属于一次新提交。单纯切换测试响应或点击重试都保留原提交。
    if (event.detail.value === this.data.name) return
    this.submission = null
    this.setData({ name: event.detail.value })
    if (this.data.state !== 'expired') this.setData({ state: 'ready', message: '' })
  },

  async submit() {
    if (this.data.state !== 'ready' && this.data.state !== 'retry') return
    const name = this.data.name.trim()
    if (!name) return this.setData({ message: '请填写菜名' })
    this.setData({ state: 'sending', message: '正在提交…' })
    try {
      if (!this.submission) {
        this.submission = this.demo.client.createSubmission({
          path: '/households/7/recipes',
          data: {
            name, category: '荤菜', difficulty: '简单', base_servings: 3,
            ingredients: [{ name: '鸡蛋', quantity: 2, unit: '个' }],
            steps: [{ instruction: '炒熟', heat: '中火', minutes: 5 }]
          }
        })
      }
      const result = await this.submission.send()
      this.setData({ state: 'saved', message: result.message + '，菜谱 ID ' + result.data.id })
    } catch (error) {
      let state = 'failed'
      if (error.retryable) state = 'retry'
      if (error.code === 'UNAUTHENTICATED') state = 'expired'
      this.setData({ state, message: error.message })
    }
  },

  restoreSession() {
    this.demo.login()
    this.setData({ scenario: 'success', state: 'ready', message: '测试会话已恢复，可以继续提交' })
  }
})
