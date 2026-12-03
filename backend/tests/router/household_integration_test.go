package router_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/router"
	"xh_kit/backend/internal/token"
)

type testAPI struct {
	*testing.T
	db     *sqlx.DB
	router http.Handler
}

func integration(t *testing.T) testAPI {
	t.Helper()
	dsn := os.Getenv("XH_TEST_DSN")
	if dsn == "" {
		t.Skip("set XH_TEST_DSN to a migrated, disposable MySQL database")
	}
	db, err := sqlx.Connect("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return testAPI{t, db, router.Business{DB: db, AppID: "integration", AppSecret: "test"}.Router(db)}
}

func (a testAPI) call(method, path, body, access string) (int, map[string]any) {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+access)
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		a.Errorf("invalid response: %v", err)
	}
	return w.Code, result
}

func (a testAPI) user() (string, string) {
	a.Helper()
	access, err := token.New()
	if err != nil {
		a.Fatal(err)
	}
	res, err := a.db.Exec("INSERT INTO app_user(wx_appid,wx_openid,nickname) VALUES('test',?,'测试')", access)
	if err != nil {
		a.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		a.Fatal(err)
	}
	_, err = a.db.Exec("INSERT INTO business_session VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 1 HOUR)", id, token.Digest(access))
	if err != nil {
		a.Fatal(err)
	}
	return fmt.Sprint(id), access
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoginAndRotate(t *testing.T) {
	a := integration(t)
	prefix, _ := token.New()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		code := r.URL.Query().Get("js_code")
		body := fmt.Sprintf(`{"openid":"%s%s"}`, prefix, code)
		if code == "invalid" {
			body = `{"errcode":40029}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	a.router = router.Business{DB: a.db, AppID: "integration", AppSecret: "test", HTTPClient: client}.Router(a.db)
	login := func(code string) map[string]any {
		status, r := a.call("POST", "/sessions", fmt.Sprintf(`{"code":"%s"}`, code), "")
		if status != 201 {
			t.Fatal(r)
		}
		return r["data"].(map[string]any)
	}
	one := login("a")
	again := login("a")
	other := login("b")
	if one["user_id"] != again["user_id"] || one["user_id"] == other["user_id"] {
		t.Fatal("identity mismatch")
	}
	if s, _ := a.call("GET", "/sessions/current", "", one["access_token"].(string)); s != 401 {
		t.Fatal(s)
	}
	if s, _ := a.call("GET", "/sessions/current", "", again["access_token"].(string)); s != 200 {
		t.Fatal(s)
	}
	if s, _ := a.call("GET", "/session", "", again["access_token"].(string)); s != 200 {
		t.Fatal(s)
	}
	if s, _ := a.call("POST", "/sessions", `{"code":"invalid"}`, ""); s != 400 {
		t.Fatal(s)
	}
}

func TestCreateHousehold(t *testing.T) {
	a := integration(t)
	_, access := a.user()
	if st, r := a.call("GET", "/households/current", "", access); st != 200 || r["data"] != nil {
		t.Fatal(r)
	}
	if st, _ := a.call("POST", "/households", `{"name":"  ","display_name":"我"}`, access); st != 400 {
		t.Fatal(st)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, r := a.call("POST", "/households", `{"name":"厨房","display_name":"我"}`, access)
			if st != 200 && st != 201 {
				t.Error(r)
				return
			}
			h := r["data"].(map[string]any)
			if len(h["pantry"].([]any)) != 12 {
				t.Error("default pantry")
			}
			ids <- h["id"].(string)
		}()
	}
	wg.Wait()
	close(ids)
	var first string
	for id := range ids {
		if first != "" && first != id {
			t.Fatal("duplicate household")
		}
		first = id
	}
	// Force the member insert to fail after the household insert.
	_, second := a.user()
	marker, _ := token.New()
	// Restrict this failure to this test's connection, so parallel suites can write real members.
	a.db.SetMaxOpenConns(1)
	_, err := a.db.Exec(`CREATE TEMPORARY TABLE household_member (
    household_id BIGINT, user_id BIGINT, left_at DATETIME(6), display_name VARCHAR(128) CHECK (display_name = '')
  ) ENGINE=InnoDB`)
	if err != nil {
		t.Fatal(err)
	}

	st, _ := a.call("POST", "/households", fmt.Sprintf(`{"name":"%s","display_name":"%s"}`, marker, marker), second)
	var n int
	if err := a.db.Get(&n, "SELECT COUNT(*) FROM household WHERE name=?", marker); err != nil || n != 0 || st != 500 {
		t.Fatalf("rollback count=%d status=%d err=%v", n, st, err)
	}
}
