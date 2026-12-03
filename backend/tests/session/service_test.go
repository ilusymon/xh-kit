package session_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/sirupsen/logrus"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/router"
	"xh_kit/backend/internal/session"
)

type httpClientFunc func(*http.Request) (*http.Response, error)

func (f httpClientFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestWeChatClientsAreIsolated(t *testing.T) {
	for _, openID := range []string{"first-account", "second-account"} {
		openID := openID
		t.Run(openID, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			client := httpClientFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Context() != ctx || r.URL.Query().Get("js_code") != "once" {
					t.Fatal("login request did not receive the caller's context and code")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"openid":%q}`, openID))),
				}, nil
			})
			got, err := session.ExchangeCode(ctx, client, "test-app", "test-secret", "once")
			if err != nil || got != openID || calls != 1 {
				t.Fatalf("openid=%q calls=%d error=%v", got, calls, err)
			}
		})
	}
}

func TestWeChatRejectionDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		code   int
		status int
		issue  string
	}{
		{40029, 400, "微信登录凭据无效，请重新登录"},
		{40163, 400, "微信登录凭据已被使用，请重新登录"},
		{40013, 500, ""},
		{40125, 500, ""},
		{45011, 500, ""},
	} {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			calls := 0
			client := httpClientFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				query := r.URL.Query()
				if r.URL.Scheme != "https" || r.URL.Host != "api.weixin.qq.com" ||
					r.URL.Path != "/sns/jscode2session" || query.Get("appid") != "test-app" ||
					query.Get("secret") != "private-secret" || query.Get("js_code") != "private-code" ||
					query.Get("grant_type") != "authorization_code" {
					t.Fatal("incorrect WeChat exchange parameters")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
					fmt.Sprintf(`{"errcode":%d,"errmsg":"private-upstream-response"}`, tc.code),
				))}, nil
			})
			_, err := session.ExchangeCode(context.Background(), client, "test-app", "private-secret", "private-code")
			var upstream *apperr.WeChatLoginError
			if !errors.As(err, &upstream) || upstream.Code != tc.code || strings.Contains(err.Error(), "private-") {
				t.Fatalf("unexpected exchange error: %v", err)
			}
			var validation *apperr.ValidationError
			if got := errors.As(fmt.Errorf("wrapped: %w", err), &validation); got != (tc.status == 400) {
				t.Fatalf("validation error identity = %v", got)
			}

			// Open is lazy; rejected codes must return before any database connection is used.
			db, err := sql.Open("mysql", "")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var logs bytes.Buffer
			logger := logrus.New()
			logger.SetOutput(&logs)
			logger.SetFormatter(&logrus.JSONFormatter{})
			r := (router.Business{
				DB: sqlx.NewDb(db, "mysql"), AppID: "test-app", AppSecret: "private-secret",
				HTTPClient: client, Logger: logger,
			}).Router(nil)
			response := httptest.NewRecorder()
			r.ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/sessions", strings.NewReader(`{"code":"private-code"}`)))
			var body struct {
				Code    string                `json:"code"`
				TraceID string                `json:"trace_id"`
				Details []httpapi.ErrorDetail `json:"details"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			wantCode := "INTERNAL_ERROR"
			if tc.status == 400 {
				wantCode = "VALIDATION_ERROR"
				if len(body.Details) != 1 || body.Details[0].Field != "code" || body.Details[0].Issue != tc.issue {
					t.Fatalf("unexpected field details: %+v", body.Details)
				}
			}
			if response.Code != tc.status || body.Code != wantCode || calls != 2 ||
				body.TraceID == "" || body.TraceID != response.Header().Get("X-Request-ID") {
				t.Fatalf("unexpected response: status=%d body=%s calls=%d", response.Code, response.Body.String(), calls)
			}
			var diagnostic struct {
				Message string `json:"msg"`
				Code    int    `json:"wechat_errcode"`
				AppID   string `json:"wechat_app_id"`
				TraceID string `json:"trace_id"`
			}
			logText := logs.String()
			if err := json.NewDecoder(strings.NewReader(logText)).Decode(&diagnostic); err != nil {
				t.Fatal(err)
			}
			if diagnostic.Message != "WeChat login rejected" || diagnostic.Code != tc.code ||
				diagnostic.AppID != "test-app" || diagnostic.TraceID != body.TraceID {
				t.Fatalf("unexpected diagnostic: %+v", diagnostic)
			}
			if strings.Contains(logText, "private-") || strings.Contains(response.Body.String(), "private-") {
				t.Fatal("credentials or upstream response exposed")
			}
		})
	}
}
