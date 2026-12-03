package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/token"
)

// HTTPClient is the WeChat login service's outbound HTTP dependency.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

type service struct {
	client        HTTPClient
	db            *sqlx.DB
	appID, secret string
}

func (s service) login(ctx context.Context, code string) (Session, error) {
	if strings.TrimSpace(code) == "" {
		return Session{}, &apperr.ValidationError{Field: "code", Reason: "请重新获取微信登录凭据"}
	}

	if s.db == nil || s.client == nil || s.appID == "" || s.secret == "" {
		return Session{}, errors.New("login is not configured")
	}
	openID, err := ExchangeCode(ctx, s.client, s.appID, s.secret, code)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	access, err := token.New()
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	id, err := database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (string, error) {
		id, err := findOrCreateUser(ctx, tx, s.appID, openID)
		if err != nil {
			return "", err
		}
		return id, saveSession(ctx, tx, id, token.Digest(access), expires)
	})
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return Session{UserID: id, AccessToken: access, ExpiresAt: expires}, nil
}

// ExchangeCode exchanges one WeChat login code for its stable user identity.
func ExchangeCode(ctx context.Context, client HTTPClient, appID, secret, code string) (string, error) {
	params := url.Values{"appid": {appID}, "secret": {secret}, "js_code": {code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.weixin.qq.com/sns/jscode2session?"+params.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var wx struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&wx) != nil {
		return "", errors.New("invalid WeChat response")
	}
	if wx.ErrCode != 0 {
		failure := &apperr.WeChatLoginError{Code: wx.ErrCode}
		switch wx.ErrCode {
		case 40029:
			failure.Cause = &apperr.ValidationError{Field: "code", Reason: "微信登录凭据无效，请重新登录"}
		case 40163:
			failure.Cause = &apperr.ValidationError{Field: "code", Reason: "微信登录凭据已被使用，请重新登录"}
		}
		return "", failure
	}
	if wx.OpenID == "" {
		return "", errors.New("WeChat login failed")
	}
	return wx.OpenID, nil
}

func (s service) authenticate(ctx context.Context, access string) (string, error) {
	if s.db == nil {
		return "", errors.New("session database unavailable")
	}
	user, err := activeUser(ctx, s.db, token.Digest(access))
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("authenticate session: %w", apperr.ErrUnauthenticated)
	}
	return user, err
}
