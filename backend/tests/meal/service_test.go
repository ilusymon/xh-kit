package meal_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/meal"
)

func TestValidationBeforeMealWrites(t *testing.T) {
	engine := gin.New()
	private := engine.Group(api.Prefix, func(c *gin.Context) { api.SetUserID(c, "21") })
	meal.NewHandler(nil, nil, api.NewValidator()).Register(private)

	const validUUID = "4219a628-e86e-4214-9911-7ab1360abf48"
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		field  string
	}{
		{
			name:   "confirm invalid meal_type",
			method: "POST",
			path:   "/households/7/meals",
			body:   `{"request_id":"` + validUUID + `","draft_id":"501","revision":1,"service_date":"2026-12-02","meal_type":"midnight"}`,
			field:  "meal_type",
		},
		{
			name:   "confirm invalid calendar date",
			method: "POST",
			path:   "/households/7/meals",
			body:   `{"request_id":"` + validUUID + `","draft_id":"501","revision":1,"service_date":"2026-02-30","meal_type":"dinner"}`,
			field:  "service_date",
		},
		{
			name:   "confirm shanghai date mismatch with target_at",
			method: "POST",
			path:   "/households/7/meals",
			body:   `{"request_id":"` + validUUID + `","draft_id":"501","revision":1,"service_date":"2026-12-01","meal_type":"dinner","target_at":"2026-12-01T16:30:00Z"}`,
			field:  "target_at",
		},
		{
			name:   "update dishes empty list",
			method: "PUT",
			path:   "/households/7/meals/502/dishes",
			body:   `{"revision":1,"recipe_ids":[]}`,
			field:  "recipe_ids",
		},
		{
			name:   "update dishes duplicate recipe id",
			method: "PUT",
			path:   "/households/7/meals/502/dishes",
			body:   `{"revision":1,"recipe_ids":["301","301"]}`,
			field:  "recipe_ids[1]",
		},
		{
			name:   "list meals invalid status filter",
			method: "GET",
			path:   "/households/7/meals?status=draft",
			field:  "status",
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
		})
	}
}
