package api_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/router"
)

func TestSemanticErrorResponses(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		details []httpapi.ErrorDetail
	}{
		{"unauthenticated", apperr.ErrUnauthenticated, 401, "UNAUTHENTICATED", nil},
		{"forbidden", apperr.ErrForbidden, 403, "HOUSEHOLD_FORBIDDEN", nil},
		{"owner required", apperr.ErrOwnerRequired, 403, "HOUSEHOLD_OWNER_REQUIRED", nil},
		{"owner cannot leave", apperr.ErrOwnerCannotLeave, 409, "HOUSEHOLD_OWNER_CANNOT_LEAVE", nil},
		{"revision conflict", &apperr.RevisionConflictError{Field: "revision", CurrentRevision: 4}, 409, "REVISION_CONFLICT",
			[]httpapi.ErrorDetail{{Field: "revision", CurrentRevision: 4}}},
		{"idempotency conflict", apperr.ErrIdempotencyConflict, 409, "IDEMPOTENCY_CONFLICT", nil},
		{"empty draft", apperr.ErrEmptyDraft, 409, "EMPTY_DRAFT", nil},
		{"recipe name taken", apperr.ErrRecipeNameTaken, 409, "RECIPE_NAME_TAKEN", nil},
		{"meal completed", apperr.ErrMealCompleted, 409, "MEAL_COMPLETED", nil},
		{"not found", apperr.ErrNotFound, 404, "RESOURCE_NOT_FOUND", nil},
		{"invalid invite", apperr.ErrInviteInvalid, 410, "INVITE_INVALID", nil},
		{"validation", &apperr.ValidationError{Field: "code", Reason: "微信登录凭据已失效，请重新登录"}, 400, "VALIDATION_ERROR",
			[]httpapi.ErrorDetail{{Field: "code", Issue: "微信登录凭据已失效，请重新登录"}}},
		{"same text different identity", errors.New("resource not found"), 500, "INTERNAL_ERROR", nil},
		{"unknown", errors.New("private database failure"), 500, "INTERNAL_ERROR", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			router := router.Router(nil)
			router.GET("/api/v1/error", func(c *gin.Context) {
				err := fmt.Errorf("private service context: %w", fmt.Errorf("private repo context: %w", tc.err))
				httpapi.FailError(c, err)
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/error", nil))
			var body struct {
				Code    string                `json:"code"`
				Data    any                   `json:"data"`
				TraceID string                `json:"trace_id"`
				Details []httpapi.ErrorDetail `json:"details"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			wantDetails := tc.details
			if wantDetails == nil {
				wantDetails = []httpapi.ErrorDetail{}
			}
			if response.Code != tc.status || body.Code != tc.code || body.Data != nil ||
				!reflect.DeepEqual(body.Details, wantDetails) || body.TraceID == "" ||
				body.TraceID != response.Header().Get("X-Request-ID") || strings.Contains(response.Body.String(), "private") {
				t.Fatalf("unexpected response %d %s", response.Code, response.Body.String())
			}
		})
	}
}
