package api_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/router"
)

func TestBindJSON(t *testing.T) {
	type recipe struct {
		Steps []struct {
			Minutes int `json:"step_minutes" binding:"gte=1,lte=240"`
		} `json:"steps" binding:"required,min=1,dive"`
	}
	router := router.Router(nil)
	validator := httpapi.NewValidator()
	router.POST("/api/v1/recipes", func(c *gin.Context) {
		var input recipe
		if !httpapi.BindJSON(c, &input, validator) {
			return
		}
		httpapi.Created(c, "已保存", input.Steps[0].Minutes)
	})
	fixture, err := os.ReadFile(filepath.Join("..", "testdata", "api", "binding.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Body  string `json:"body"`
		Field string `json:"field"`
	}
	if err := json.Unmarshal(fixture, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("binding fixtures must contain test cases")
	}
	for _, tc := range cases {
		t.Run(tc.Body, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/recipes", strings.NewReader(tc.Body)))
			if tc.Field == "" {
				if w.Code != 201 || !strings.Contains(w.Body.String(), `"data":1`) {
					t.Fatal(w.Body.String())
				}
				return
			}
			var got struct {
				Code    string
				Data    any
				TraceID string `json:"trace_id"`
				Details []httpapi.ErrorDetail
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if w.Code != 400 || got.Code != string(httpapi.ValidationError) || got.Data != nil || got.TraceID == "" ||
				got.TraceID != w.Header().Get("X-Request-ID") || len(got.Details) != 1 ||
				got.Details[0].Field != tc.Field || got.Details[0].Issue == "" || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestBusinessRequestDeadline(t *testing.T) {
	router := router.Router(nil)
	var ctx context.Context
	router.GET("/api/v1/items", func(c *gin.Context) {
		ctx = c.Request.Context()
		httpapi.OK(c, "成功", nil)
	})
	for _, timeout := range []time.Duration{time.Hour, time.Second} {
		start := time.Now()
		parent, cancel := context.WithTimeout(context.Background(), timeout)
		req := httptest.NewRequest("GET", "/api/v1/items", nil).WithContext(parent)
		router.ServeHTTP(httptest.NewRecorder(), req)
		deadline, ok := ctx.Deadline()
		parentDeadline, _ := parent.Deadline()
		err := ctx.Err()
		cancel()
		if !ok || deadline.After(parentDeadline) || deadline.After(time.Now().Add(10*time.Second)) ||
			deadline.Before(start.Add(min(timeout, 10*time.Second))) || err != context.Canceled {
			t.Fatalf("unexpected request deadline %v or cancellation %v", deadline, ctx.Err())
		}
	}
}
