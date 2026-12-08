package router_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"xh_kit/backend/internal/router"
)

func TestProtectedDomainRoutes(t *testing.T) {
	router := router.Router(nil)
	for _, request := range []struct{ method, path string }{
		{"GET", "/sessions/current"},
		{"GET", "/session"},
		{"GET", "/personal/kitchen"},
		{"GET", "/households/current"},
		{"GET", "/households"},
		{"POST", "/households"},
		{"GET", "/households/7"},
		{"DELETE", "/households/7"},
		{"GET", "/households/7/members"},
		{"DELETE", "/households/7/members/current"},
		{"GET", "/households/7/members/21"},
		{"PUT", "/households/7/selection"},
		{"POST", "/households/7/invites"},
		{"GET", "/invites/" + strings.Repeat("X", 43)},
		{"POST", "/invites/" + strings.Repeat("X", 43) + "/memberships"},
		{"POST", "/invites/preview"},
		{"POST", "/invites/join"},
		{"POST", "/images"},
		{"PUT", "/images/1/completion"},
		{"POST", "/households/7/recipes"},
		{"GET", "/households/7/recipes"},
		{"GET", "/households/7/favorite-recipes"},
		{"GET", "/households/7/recipes/1"},
		{"PUT", "/households/7/recipes/1"},
		{"DELETE", "/households/7/recipes/1"},
		{"PUT", "/households/7/recipes/1/favorite"},
		{"DELETE", "/households/7/recipes/1/favorite"},
		{"GET", "/households/7/draft"},
		{"GET", "/households/7/drafts/current"},
		{"GET", "/households/7/drafts/1"},
		{"PATCH", "/households/7/draft"},
		{"PUT", "/households/7/draft/dishes/1"},
		{"DELETE", "/households/7/draft/dishes/1"},
		{"DELETE", "/households/7/draft/dishes"},
		{"POST", "/households/7/draft/random"},
		{"POST", "/households/7/meals"},
		{"GET", "/households/7/meals"},
		{"GET", "/households/7/meals/1"},
		{"PUT", "/households/7/meals/1/dishes"},
		{"PUT", "/households/7/meals/1/completion"},
		{"POST", "/households/7/meals/1/shares"},
		{"GET", "/households/7/stats"},
		{"GET", "/meal-shares/" + strings.Repeat("X", 43)},
		{"GET", "/households/7/shopping"},
		{"PUT", "/households/7/shopping/checks"},
		{"PUT", "/households/7/draft/diners"},
		{"PUT", "/households/7/meals/diners"},
		{"PUT", "/households/7/meals/1/diners"},
		{"GET", "/households/7/pantry"},
		{"PUT", "/households/7/pantry"},
		{"POST", "/households/7/pantry"},
		{"DELETE", "/households/7/pantry"},
		{"POST", "/households/7/meals/1/extras"},
		{"PUT", "/households/7/meals/1/extras/1/check"},
		{"DELETE", "/households/7/meals/1/extras/1"},
		{"POST", "/households/7/shopping-shares"},
		{"GET", "/shopping-shares/" + strings.Repeat("X", 43)},
	} {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(request.method, "/api/v1"+request.path, nil))
			var body struct {
				Code    string
				TraceID string `json:"trace_id"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != 401 || body.Code != "UNAUTHENTICATED" || body.TraceID == "" ||
				body.TraceID != response.Header().Get("X-Request-ID") {
				t.Fatalf("unexpected response %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestLoginValidatesBeforeAuthentication(t *testing.T) {
	for _, code := range []string{"", "  "} {
		response := httptest.NewRecorder()
		body, err := json.Marshal(map[string]string{"code": code})
		if err != nil {
			t.Fatal(err)
		}
		router.Router(nil).ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/sessions", strings.NewReader(string(body))))
		if response.Code != 400 || !strings.Contains(response.Body.String(), `"field":"code"`) {
			t.Fatalf("unexpected response %d %s", response.Code, response.Body.String())
		}
	}
}
