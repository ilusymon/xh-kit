package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

func TestBusinessResponses(t *testing.T) {
	tests := []struct {
		name   string
		handle gin.HandlerFunc
		status int
		body   string
	}{
		{"ok", func(c *gin.Context) { OK(c, "已完成", nil) }, 200,
			`{"code":"OK","message":"已完成","data":null}`},
		{"created", func(c *gin.Context) { Created(c, "已保存", gin.H{"id": "9007199254740993"}) }, 201,
			`{"code":"OK","message":"已保存","data":{"id":"9007199254740993"}}`},
		{"empty page", func(c *gin.Context) { OK(c, "成功", Page([]string(nil), nil)) }, 200,
			`{"code":"OK","message":"成功","data":{"items":[],"next_cursor":null}}`},
		{"unauthenticated", func(c *gin.Context) { Fail(c, Unauthenticated) }, 401,
			`{"code":"UNAUTHENTICATED","message":"请重新登录","data":null,"details":[]}`},
		{"forbidden", func(c *gin.Context) { Fail(c, HouseholdForbidden) }, 403,
			`{"code":"HOUSEHOLD_FORBIDDEN","message":"没有该家庭的访问权限","data":null,"details":[]}`},
		{"conflict", func(c *gin.Context) { Fail(c, RevisionConflict, ErrorDetail{Field: "revision", CurrentRevision: 4}) }, 409,
			`{"code":"REVISION_CONFLICT","message":"内容已被修改，请刷新后重试","data":null,"details":[{"field":"revision","current_revision":4}]}`},
		{"validation", func(c *gin.Context) {
			Fail(c, ValidationError, ErrorDetail{Field: "steps[0].minutes", Issue: "每步时长须为 1–240 分钟"})
		}, 400,
			`{"code":"VALIDATION_ERROR","message":"请检查提交的字段","data":null,"details":[{"field":"steps[0].minutes","issue":"每步时长须为 1–240 分钟"}]}`},
		{"panic", func(*gin.Context) { panic("private failure") }, 500,
			`{"code":"INTERNAL_ERROR","message":"服务暂时不可用","data":null,"details":[]}`},
		{"missing route", nil, 404,
			`{"code":"RESOURCE_NOT_FOUND","message":"资源不存在","data":null,"details":[]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			router := Router(nil)
			const path = "/api/v1/test"
			if tc.handle != nil {
				router.GET(path, tc.handle)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			var got, want map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
				t.Fatal(err)
			}
			id := w.Header().Get("X-Request-ID")
			if id == "" {
				t.Fatal("missing X-Request-ID")
			}
			want["trace_id"] = id
			if !reflect.DeepEqual(got, want) {
				t.Errorf("response = %v, want %v", got, want)
			}
		})
	}
}

func TestTracePerAttempt(t *testing.T) {
	var logs bytes.Buffer
	previous := logrus.StandardLogger().Out
	logrus.SetOutput(&logs)
	t.Cleanup(func() { logrus.SetOutput(previous) })

	router := Router(nil)
	router.GET("/api/v1/items/:id", func(c *gin.Context) {
		OK(c, "成功", TraceID(c.Request.Context()))
	})
	var first string
	for i := 0; i < 2; i++ {
		logs.Reset()
		req := httptest.NewRequest("GET", "/api/v1/items/private-id?code=private-code", nil)
		req.Header.Set("X-Request-ID", "client-supplied")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		id := w.Header().Get("X-Request-ID")
		if id == "" || id == first || id == "client-supplied" || !strings.Contains(w.Body.String(), `"data":"`+id+`"`) {
			t.Fatalf("unexpected trace ID %q, response %s", id, w.Body.String())
		}
		if !strings.Contains(logs.String(), id) || !strings.Contains(logs.String(), "/api/v1/items/:id") || strings.Contains(logs.String(), "private-") {
			t.Fatalf("unexpected access log %q", logs.String())
		}
		first = id
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Header().Get("X-Request-ID") != "" || w.Body.String() != `{"status":"ok"}` {
		t.Fatalf("unexpected probe response %s", w.Body.String())
	}
}
