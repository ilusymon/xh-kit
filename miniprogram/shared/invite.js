const {toast, url} = require('./page')
module.exports = {
  async invite() {
    const home = this.data.household
    if (!home) return toast('请先创建或加入家庭')
    if (this.preparingInvite) return
    this.preparingInvite = true
    try {
      const {data} = await getApp().api.request({path: '/households/' + home.id + '/invites', method: 'POST'})
      if (home.id === this.data.household?.id) this.setData({sheet: 'invite', invitation: data})
    } catch (error) { toast(error.message) }
    finally { this.preparingInvite = false }
  },
  copyInviteCode() {
    const token = this.data.invitation && this.data.invitation.token
    if (!token || typeof wx === 'undefined' || !wx.setClipboardData) return
    wx.setClipboardData({
      data: token,
      success: () => toast('邀请码已复制')
    })
  },
  onShareAppMessage(event) {
    const invitation = this.data.invitation
    if (event && event.from === 'button' && this.data.sheet === 'invite' && invitation) {
      return {title: invitation.inviter_name + '邀请你加入「' + invitation.household_name + '」',
        path: url('invite', {token: invitation.token})}
    }
    return {title: '星禾小灶', path: url('index')}
  }
}
