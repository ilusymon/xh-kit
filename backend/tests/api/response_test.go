package api_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/router"
)

func TestBusinessResponses(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "testdata", "api", "responses.json"))
	if err != nil {
		t.Fatal(err)
	}
	var responses map[string]json.RawMessage
	if err := json.Unmarshal(fixture, &responses); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		handle gin.HandlerFunc
		status int
	}{
		{"ok", func(c *gin.Context) { httpapi.OK(c, "已完成", nil) }, 200},
		{"created", func(c *gin.Context) { httpapi.Created(c, "已保存", gin.H{"id": "9007199254740993"}) }, 201},
		{"empty page", func(c *gin.Context) { httpapi.OK(c, "成功", httpapi.Page([]string(nil), nil)) }, 200},
		{"unauthenticated", func(c *gin.Context) { httpapi.Fail(c, httpapi.Unauthenticated) }, 401},
		{"forbidden", func(c *gin.Context) { httpapi.Fail(c, httpapi.HouseholdForbidden) }, 403},
		{"conflict", func(c *gin.Context) {
			httpapi.Fail(c, httpapi.RevisionConflict, httpapi.ErrorDetail{Field: "revision", CurrentRevision: 4})
		}, 409},
		{"validation", func(c *gin.Context) {
			httpapi.Fail(c, httpapi.ValidationError, httpapi.ErrorDetail{Field: "steps[0].minutes", Issue: "每步时长须为 1–240 分钟"})
		}, 400},
		{"panic", func(*gin.Context) { panic("private failure") }, 500},
		{"missing route", nil, 404},
	}
	if len(responses) != len(tests) {
		t.Fatal("response fixtures must match the executed cases")
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			router := router.Router(nil)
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
			expected, ok := responses[tc.name]
			if !ok {
				t.Fatal("missing response fixture")
			}
			if err := json.Unmarshal(expected, &want); err != nil {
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
	t.Parallel()
	var logs bytes.Buffer
	logger := logrus.New()
	logger.SetOutput(&logs)
	router := (router.Business{Logger: logger}).Router(nil)
	router.GET("/api/v1/items/:id", func(c *gin.Context) {
		httpapi.OK(c, "成功", httpapi.TraceID(c.Request.Context()))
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
