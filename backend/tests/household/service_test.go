package household_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/household"
)

func TestValidationBeforeHouseholdWrites(t *testing.T) {
	engine := gin.New()
	private := engine.Group(api.Prefix, func(c *gin.Context) { api.SetUserID(c, "21") })
	household.NewHandler(nil, api.NewValidator()).Register(private)
	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
		field  string
	}{
		{"household name", "POST", "/households", `{"name":"  ","display_name":"家人"}`, "name"},
		{"creator display", "POST", "/households", `{"name":"厨房","display_name":"  "}`, "display_name"},
		{"joining display", "POST", "/invites/" + strings.Repeat("X", 43) + "/memberships", `{"display_name":"  "}`, "display_name"},
		{"leave invalid id", "DELETE", "/households/abc/members/current", "", "household_id"},
		{"dissolve invalid id", "DELETE", "/households/0", "", "household_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(tc.method, api.Prefix+tc.path, strings.NewReader(tc.body)))
			var body struct {
				Code    string            `json:"code"`
				Details []api.ErrorDetail `json:"details"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != 400 || body.Code != string(api.ValidationError) || len(body.Details) != 1 ||
				body.Details[0].Field != tc.field || body.Details[0].Issue == "" {
				t.Fatalf("unexpected validation response %d %s", response.Code, response.Body.String())
			}
		})
	}
}
