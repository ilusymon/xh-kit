package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestBindJSON(t *testing.T) {
	type recipe struct {
		Steps []struct {
			Minutes int `json:"step_minutes" binding:"gte=1,lte=240"`
		} `json:"steps" binding:"required,min=1,dive"`
	}
	router := Router(nil)
	router.POST("/api/v1/recipes", func(c *gin.Context) {
		var input recipe
		if !BindJSON(c, &input) {
			return
		}
		Created(c, "已保存", input.Steps[0].Minutes)
	})
	for _, tc := range []struct{ body, field string }{
		{`{"steps":[{"step_minutes":1}]}`, ""},
		{`{"steps":[{"step_minutes":1},{"step_minutes":0}]}`, "steps[1].step_minutes"},
		{`{}`, "steps"},
		{`{"steps":[{"step_minutes":3},{"step_minutes":"secret"}]}`, "steps[1].step_minutes"},
		{`{"steps":"secret"}`, "steps"},
		{`{"steps":`, "body"},
		{`{} {}`, "body"},
		{`null`, "body"},
		{"", "body"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/recipes", strings.NewReader(tc.body)))
			if tc.field == "" {
				if w.Code != 201 || !strings.Contains(w.Body.String(), `"data":1`) {
					t.Fatal(w.Body.String())
				}
				return
			}
			var got struct {
				response
				Details []ErrorDetail
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if w.Code != 400 || got.Code != string(ValidationError) || got.Data != nil || got.TraceID == "" ||
				got.TraceID != w.Header().Get("X-Request-ID") || len(got.Details) != 1 ||
				got.Details[0].Field != tc.field || got.Details[0].Issue == "" || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestBusinessRequestDeadline(t *testing.T) {
	router := Router(nil)
	var ctx context.Context
	router.GET("/api/v1/items", func(c *gin.Context) {
		ctx = c.Request.Context()
		OK(c, "成功", nil)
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
		if !ok || deadline.After(parentDeadline) || deadline.After(time.Now().Add(businessTimeout)) ||
			deadline.Before(start.Add(min(timeout, businessTimeout))) || err != context.Canceled {
			t.Fatalf("unexpected request deadline %v or cancellation %v", deadline, ctx.Err())
		}
	}
}
