package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/router"
)

func TestBusinessErrorDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, path, method, level, diagnostic string
		status                                int
		handle                                gin.HandlerFunc
		stack                                 bool
	}{
		{
			name: "login configuration", path: "/api/v1/sessions", method: "POST", status: 500,
			level: "error", diagnostic: "login is not configured", stack: true,
		},
		{
			name: "wrapped database error", status: 500, level: "error", stack: true,
			diagnostic: "create session: table business_session does not exist",
			handle: func(c *gin.Context) {
				httpapi.FailError(c, fmt.Errorf("create session: %w", errors.New("table business_session does not exist")))
			},
		},
		{
			name: "upstream credentials", status: 500, level: "error", stack: true,
			diagnostic: "create session: Get \"[redacted URL]\": connection refused",
			handle: func(c *gin.Context) {
				httpapi.FailError(c, fmt.Errorf("create session: %w", &url.Error{
					Op: "Get", URL: "https://api.weixin.qq.com/sns/jscode2session?secret=private-secret&js_code=private-code",
					Err: errors.New("connection refused"),
				}))
			},
		},
		{
			name: "panic", status: 500, level: "error", diagnostic: "panic recovered (string)", stack: true,
			handle: func(*gin.Context) { panic("private-panic-value") },
		},
		{
			name: "panic after write", status: 200, level: "error", diagnostic: "panic recovered (string)", stack: true,
			handle: func(c *gin.Context) {
				httpapi.OK(c, "成功", nil)
				panic("private-panic-value")
			},
		},
		{
			name: "direct internal failure", status: 500, level: "error", stack: true,
			handle: func(c *gin.Context) { httpapi.Fail(c, httpapi.InternalError) },
		},
		{
			name: "expected business failure", status: 401, level: "info",
			handle: func(c *gin.Context) {
				httpapi.FailError(c, fmt.Errorf("private-context: %w", apperr.ErrUnauthenticated))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := logrus.New()
			logger.SetOutput(&logs)
			logger.SetFormatter(&logrus.JSONFormatter{})
			r := (router.Business{Logger: logger}).Router(nil)
			if tc.path == "" {
				tc.path, tc.method = "/api/v1/diagnostic/:id", "GET"
				r.GET(tc.path, tc.handle)
			}
			req := httptest.NewRequest(tc.method, strings.ReplaceAll(tc.path, ":id", "private-id")+"?code=private-query", strings.NewReader(`{"code":"private-body"}`))
			req.Header.Set("Authorization", "Bearer private-token")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			var entry struct {
				Level   string `json:"level"`
				TraceID string `json:"trace_id"`
				Route   string `json:"route"`
				Error   string `json:"error"`
				Stack   string `json:"stack"`
			}
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Level != tc.level || entry.Error != tc.diagnostic || entry.Route != tc.path ||
				entry.TraceID == "" || entry.TraceID != w.Header().Get("X-Request-ID") {
				t.Fatalf("unexpected diagnostic log: %s", logs.String())
			}
			if tc.stack != (entry.Stack != "") || (tc.stack && !strings.Contains(entry.Stack, "handler.go") && !strings.Contains(entry.Stack, "TestBusinessErrorDiagnostics")) {
				t.Fatal("server failures must include a handler stack; expected business failures must not")
			}
			if strings.Contains(logs.String(), "private-") || strings.Contains(w.Body.String(), "private-") ||
				(tc.diagnostic != "" && strings.Contains(w.Body.String(), tc.diagnostic)) {
				t.Fatal("credentials, request data or internal diagnostics were exposed")
			}
		})
	}
}
