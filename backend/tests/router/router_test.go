package router_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"xh_kit/backend/internal/router"
)

type offline struct{}

func (offline) PingContext(context.Context) error { return errors.New("offline") }

func TestProbes(t *testing.T) {
	for _, tc := range []struct {
		path string
		db   router.Pinger
		want int
	}{
		{"/healthz", offline{}, 200}, {"/readyz", nil, 200}, {"/readyz", offline{}, 503},
	} {
		w := httptest.NewRecorder()
		router.Router(tc.db).ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s returned %d, want %d", tc.path, w.Code, tc.want)
		}
	}
}
