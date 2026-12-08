package recipe_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/recipe"
)

func TestScaleAmount(t *testing.T) {
	qty150 := 150.0
	if got := recipe.ScaleAmount(&qty150, "", 3, 6); got != "300" {
		t.Fatalf("ScaleAmount(150, 3->6) = %q, want 300", got)
	}
	qty1 := 1.0
	if got := recipe.ScaleAmount(&qty1, "", 2, 3); got != "1½" {
		t.Fatalf("ScaleAmount(1, 2->3) = %q, want 1½", got)
	}
	if got := recipe.ScaleAmount(nil, "适量", 3, 8); got != "适量" {
		t.Fatalf("ScaleAmount(适量) = %q, want 适量", got)
	}
}

func TestValidationBeforeRecipeWrites(t *testing.T) {
	engine := gin.New()
	private := engine.Group(api.Prefix, func(c *gin.Context) { api.SetUserID(c, "21") })
	recipe.NewHandler(nil, nil, api.NewValidator()).Register(private)

	const validUUID = "54bbb54c-a4ea-4b44-a3db-35e4fae07ba1"
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		field  string
		issue  string
	}{
		{
			name:   "invalid uuid",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"bad-uuid","name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"番茄","quantity":2,"unit":"个"}],"steps":[{"instruction":"炒","heat":"中火","minutes":5}]}`,
			field:  "request_id",
		},
		{
			name:   "name too long",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"` + validUUID + `","name":"名字超过十二个字符的家常红烧肉","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"五花肉","quantity":500,"unit":"g"}],"steps":[{"instruction":"炖","heat":"小火","minutes":50}]}`,
			field:  "name",
		},
		{
			name:   "missing ingredients",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"` + validUUID + `","name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[],"steps":[{"instruction":"炒","heat":"中火","minutes":5}]}`,
			field:  "ingredients",
		},
		{
			name:   "missing steps",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"` + validUUID + `","name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"番茄","quantity":2,"unit":"个"}],"steps":[]}`,
			field:  "steps",
		},
		{
			name:   "step minutes out of range R01 exact",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"` + validUUID + `","name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"番茄","quantity":2,"unit":"个"}],"steps":[{"instruction":"切块","heat":"备菜","minutes":0}]}`,
			field:  "steps[0].minutes",
			issue:  "每步时长须为 1–240 分钟",
		},
		{
			name:   "non-positive quantity",
			method: "POST",
			path:   "/households/7/recipes",
			body:   `{"request_id":"` + validUUID + `","name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"番茄","quantity":0,"unit":"个"}],"steps":[{"instruction":"炒","heat":"中火","minutes":5}]}`,
			field:  "ingredients[0].quantity",
		},
		{
			name:   "invalid servings query",
			method: "GET",
			path:   "/households/7/recipes/301?servings=15",
			field:  "servings",
		},
		{
			name:   "update non-positive revision",
			method: "PUT",
			path:   "/households/7/recipes/301",
			body:   `{"revision":0,"name":"番茄炒蛋","category":"荤菜","difficulty":"简单","base_servings":3,"ingredients":[{"name":"番茄","quantity":2,"unit":"个"}],"steps":[{"instruction":"炒","heat":"中火","minutes":5}]}`,
			field:  "revision",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequest(tc.method, api.Prefix+tc.path, strings.NewReader(tc.body)))
			var resp struct {
				Code    string            `json:"code"`
				Details []api.ErrorDetail `json:"details"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if w.Code != 400 || resp.Code != string(api.ValidationError) || len(resp.Details) != 1 || resp.Details[0].Field != tc.field {
				t.Fatalf("unexpected validation %d %s", w.Code, w.Body.String())
			}
			if tc.issue != "" && resp.Details[0].Issue != tc.issue {
				t.Fatalf("issue = %q, want %q", resp.Details[0].Issue, tc.issue)
			}
		})
	}
}
