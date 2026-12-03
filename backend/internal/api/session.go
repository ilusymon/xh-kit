package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

type Business struct {
	Images           imageStorage
	DB               *sqlx.DB
	AppID, AppSecret string
}

func token() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), err
}
func digest(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func (b Business) login(c *gin.Context) {
	var in struct {
		Code string `json:"code" binding:"required,max=256"`
	}
	if !BindJSON(c, &in) {
		return
	}
	if strings.TrimSpace(in.Code) == "" {
		Fail(c, ValidationError, ErrorDetail{Field: "code", Issue: "请重新获取微信登录凭据"})
		return
	}
	if b.DB == nil || b.AppID == "" || b.AppSecret == "" {
		Fail(c, InternalError)
		return
	}
	ctx := c.Request.Context()
	params := url.Values{"appid": {b.AppID}, "secret": {b.AppSecret}, "js_code": {in.Code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.weixin.qq.com/sns/jscode2session?"+params.Encode(), nil)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	defer resp.Body.Close()
	var wx struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&wx) != nil {
		Fail(c, InternalError)
		return
	}
	if wx.ErrCode == 40029 || wx.ErrCode == 40163 {
		Fail(c, ValidationError, ErrorDetail{Field: "code", Issue: "微信登录凭据已失效，请重新登录"})
		return
	}
	if wx.ErrCode != 0 || wx.OpenID == "" {
		Fail(c, InternalError)
		return
	}
	access, err := token()
	if err != nil {
		Fail(c, InternalError)
		return
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	tx, err := b.DB.BeginTxx(ctx, nil)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO app_user(wx_appid,wx_openid,nickname) VALUES(?,?,'家庭成员')
 ON DUPLICATE KEY UPDATE id=id`, b.AppID, wx.OpenID)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	var id int64
	err = tx.GetContext(ctx, &id, "SELECT id FROM app_user WHERE wx_appid=? AND wx_openid=?", b.AppID, wx.OpenID)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO business_session(user_id,token_hash,expires_at) VALUES(?,?,?)
 ON DUPLICATE KEY UPDATE token_hash=?,expires_at=?`, id, digest(access), expires, digest(access), expires)
	if err != nil || tx.Commit() != nil {
		Fail(c, InternalError)
		return
	}
	Created(c, "登录成功", gin.H{"user_id": strconv.FormatInt(id, 10), "access_token": access, "expires_at": expires})
}
