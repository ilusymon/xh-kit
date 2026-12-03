package session_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"xh_kit/backend/internal/session"
)

type httpClientFunc func(*http.Request) (*http.Response, error)

func (f httpClientFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestWeChatClientsAreIsolated(t *testing.T) {
	for _, openID := range []string{"first-account", "second-account"} {
		openID := openID
		t.Run(openID, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			client := httpClientFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Context() != ctx || r.URL.Query().Get("js_code") != "once" {
					t.Fatal("login request did not receive the caller's context and code")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"openid":%q}`, openID))),
				}, nil
			})
			got, err := session.ExchangeCode(ctx, client, "test-app", "test-secret", "once")
			if err != nil || got != openID || calls != 1 {
				t.Fatalf("openid=%q calls=%d error=%v", got, calls, err)
			}
		})
	}
}
