package router_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"xh_kit/backend/internal/router"
)

func TestCommunityAcrossHouseholds(t *testing.T) {
	a := integration(t)
	a.router = router.Business{DB: a.db, Images: &testBucket{"https://cdn.example", "image/jpeg", 64}}.Router(a.db)
	authorID, author := a.user()
	_, reader := a.user()
	_, member := a.user()
	call := func(method, path, body, token string, status int) map[string]any {
		t.Helper()
		st, r := a.call(method, path, body, token)
		if st != status {
			t.Fatalf("%s %s: %d %v", method, path, st, r)
		}
		if status >= 400 || r["data"] == nil {
			return r
		}
		return r["data"].(map[string]any)
	}
	makeHome := func(tok string) string {
		return "/households/" + call("POST", "/households", `{"name":"厨房","display_name":"私有称呼"}`, tok, 201)["id"].(string)
	}
	source, dest := makeHome(author), makeHome(reader)
	invite := call("POST", dest+"/invites", "", reader, 201)["token"].(string)
	call("POST", "/invites/"+invite+"/memberships", `{"display_name":"同家成员"}`, member, 201)
	grant := call("POST", "/images", `{"mime_type":"image/jpeg","size":64}`, author, 201)
	call("PUT", "/images/"+grant["id"].(string)+"/completion", "", author, 200)
	dishBody := `{"request_id":"00000000-0000-4000-8000-000000000001","name":"青椒炒蛋","category":"素菜","difficulty":"简单","base_servings":2,"ingredients":[{"name":"鸡蛋","quantity":2,"unit":"个"}],"steps":[{"instruction":"炒熟","minutes":3,"heat":"中火"}]}`
	dish := call("POST", source+"/recipes", dishBody, author, 201)["id"].(string)
	foreignDish := call("POST", dest+"/recipes", dishBody, reader, 201)["id"].(string)
	draft := call("PUT", source+"/draft/dishes/"+dish, `{"selected":true}`, author, 200)
	meal := call("POST", source+"/meals", fmt.Sprintf(`{"request_id":"00000000-0000-4000-8000-000000000002","draft_id":%q,"revision":%.0f,"service_date":"2026-12-08","meal_type":"dinner"}`, draft["id"], draft["revision"]), author, 201)
	mealID := meal["id"].(string)
	tag := "测试" + authorID + "号"
	publish := func(num int, suffix string) string {
		return fmt.Sprintf(`{"request_id":"00000000-0000-4000-8000-%012d","title":"%s","body":"今天做了炒蛋","channels":["家常菜"],"cover_key":%q,"cover_ratio":1.4%s}`, num, tag, grant["object_key"], suffix)
	}
	body := publish(3, fmt.Sprintf(`,"recipe_id":%q,"meal_id":%q,"latitude":31.2,"longitude":121.4`, dish, mealID))
	call("POST", source+"/notes", body, author, 404)
	call("PUT", source+"/meals/"+mealID+"/completion", fmt.Sprintf(`{"revision":%.0f,"request_id":"00000000-0000-4000-8000-000000000099"}`, meal["revision"]), author, 200)
	nid := call("POST", source+"/notes", body, author, 201)["id"].(string)
	if again := call("POST", source+"/notes", body, author, 201); again["id"] != nid {
		t.Fatal(again)
	}
	call("POST", source+"/notes", publish(3, ""), author, 409)
	call("POST", source+"/notes", publish(7, `,"recipe_id":"`+foreignDish+`"`), author, 404)
	call("POST", source+"/notes", strings.Replace(publish(7, ""), tag, "  ", 1), author, 400)
	call("POST", source+"/notes", strings.Replace(publish(7, ""), tag, strings.Repeat("长", 21), 1), author, 400)
	call("POST", source+"/notes", body, reader, 403)
	far := call("POST", source+"/notes", publish(4, `,"latitude":31.9,"longitude":121.4`), author, 201)["id"].(string)
	plain := call("POST", source+"/notes", publish(5, ""), author, 201)["id"].(string)
	path := "/notes/" + nid
	var linked string
	if err := a.db.Get(&linked, "SELECT from_meal_id FROM note WHERE id=?", nid); err != nil || linked != mealID {
		t.Fatal(linked, err)
	}
	// Also exercise the unauthenticated read path without an Authorization header.
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+path, nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "炒熟") {
		t.Fatal(w.Body.String())
	}
	for _, private := range []string{"household_id", "meal_id", "wx_openid", "私有称呼", "latitude", "cover_key"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal(private, w.Body.String())
		}
	}
	if _, err := a.db.Exec("UPDATE note SET published_at='2026-12-08 01:00:00' WHERE author_id=?", authorID); err != nil {
		t.Fatal(err)
	}
	firstID := func(page map[string]any) string {
		t.Helper()
		items := page["items"].([]any)
		if len(items) != 1 {
			t.Fatal(page)
		}
		return items[0].(map[string]any)["id"].(string)
	}
	for _, tc := range []struct {
		query string
		ids   []string
	}{
		{"feed=recommended", []string{plain, far, nid}},
		{"feed=nearby&latitude=31.2&longitude=121.4", []string{nid, far}},
	} {
		base := "/notes?limit=1&q=" + url.QueryEscape(tag) + "&" + tc.query
		next := base
		for _, want := range tc.ids {
			page := call("GET", next, "", reader, 200)
			if got := firstID(page); got != want {
				t.Fatalf("got %s want %s", got, want)
			}
			if c := page["next_cursor"]; c != nil {
				next = base + "&cursor=" + c.(string)
				call("GET", next+"&channel=主食", "", reader, 400)
			} else {
				next = ""
			}
		}
		if next != "" {
			t.Fatal("unexpected next page", next)
		}
	}
	for _, q := range []string{"家常菜", "青椒炒蛋", "今天做了炒蛋", "测试"} {
		p := call("GET", "/notes?feed=mine&q="+url.QueryEscape(q), "", author, 200)
		if len(p["items"].([]any)) == 0 {
			t.Fatal(q, p)
		}
	}
	const on = `{"enabled":true}`
	const off = `{"enabled":false}`
	call("PUT", "/authors/"+authorID+"/follow", on, author, 400)
	call("PUT", "/authors/"+authorID+"/follow", on, reader, 200)
	if p := call("GET", "/notes?feed=following", "", reader, 200); len(p["items"].([]any)) != 3 {
		t.Fatal(p)
	}
	call("PUT", "/authors/"+authorID+"/follow", off, reader, 200)
	if p := call("GET", "/notes?feed=following", "", reader, 200); len(p["items"].([]any)) != 0 {
		t.Fatal(p)
	}
	for i := 0; i < 2; i++ {
		if n := call("PUT", path+"/like", on, reader, 200); n["likes"] != float64(1) || n["liked"] != true {
			t.Fatal(n)
		}
	}
	if n := call("GET", path, "", member, 200); n["liked"] != false {
		t.Fatal(n)
	}
	if stats := call("GET", "/personal/note-stats", "", author, 200); stats["notes"] != float64(3) || stats["likes"] != float64(1) {
		t.Fatal(stats)
	}
	call("PUT", path+"/like", off, reader, 200)
	comment := `{"request_id":"00000000-0000-4000-8000-000000000008","body":"好吃"}`
	c := call("POST", path+"/comments", comment, reader, 201)
	if again := call("POST", path+"/comments", comment, reader, 201); again["id"] != c["id"] {
		t.Fatal(again)
	}
	call("POST", path+"/comments", strings.Replace(comment, "好吃", "修改", 1), reader, 409)
	call("POST", path+"/comments", strings.Replace(comment, "好吃", "   ", 1), reader, 400)
	call("POST", path+"/comments", strings.Replace(comment, "000008", "000009", 1), reader, 201)
	cp := call("GET", path+"/comments?limit=1", "", author, 200)
	if firstID(cp) == c["id"] || firstID(call("GET", path+"/comments?limit=1&cursor="+cp["next_cursor"].(string), "", author, 200)) != c["id"] {
		t.Fatal(cp)
	}

	importPath := dest + path + "/imports"
	if r := call("POST", importPath, "{}", reader, 409); r["code"] != "RECIPE_NAME_TAKEN" {
		t.Fatal(r)
	}
	responses := make(chan map[string]any, 2)
	for _, tok := range []string{member, reader} {
		go func(access string) {
			_, r := a.call("POST", importPath, `{"name":"邻家炒蛋"}`, access)
			responses <- r
		}(tok)
	}
	var copyID string
	for i := 0; i < 2; i++ {
		r := <-responses
		if r["code"] != "OK" {
			t.Fatal(r)
		}
		id := r["data"].(map[string]any)["id"].(string)
		if copyID != "" && id != copyID {
			t.Fatal(r)
		}
		copyID = id
	}
	detail := call("GET", path+"?household_id="+strings.TrimPrefix(dest, "/households/"), "", reader, 200)
	if detail["local_recipe_id"] != copyID || detail["favorites"] != float64(2) {
		t.Fatal(detail)
	}
	for _, tok := range []string{reader, member} {
		if id := firstID(call("GET", "/notes?feed=favorites", "", tok, 200)); id != nid {
			t.Fatal(id)
		}
	}
	call("PUT", path+"/favorite", off, reader, 200)
	if n := call("PUT", path+"/favorite", off, reader, 200); n["favorites"] != float64(1) {
		t.Fatal(n)
	}
	if n := call("GET", path, "", member, 200); n["favorited"] != true {
		t.Fatal(n)
	}
	copied := call("GET", dest+"/recipes/"+copyID, "", reader, 200)
	if copied["source_note_id"] != nid || len(copied["ingredients"].([]any)) != 1 || len(copied["steps"].([]any)) != 1 {
		t.Fatal(copied)
	}
	edit := strings.Replace(strings.Replace(dishBody, "青椒炒蛋", "我家炒蛋", 1), "炒熟", "快炒", 1)
	call("PUT", dest+"/recipes/"+copyID, strings.Replace(edit, "{", `{"revision":1,`, 1), reader, 200)
	sourceRecipe, _ := json.Marshal(call("GET", path, "", reader, 200)["recipe"])
	if !strings.Contains(string(sourceRecipe), "炒熟") || strings.Contains(string(sourceRecipe), "快炒") {
		t.Fatal(string(sourceRecipe))
	}
	call("DELETE", source+"/recipes/"+dish, "", author, 200)
	if n := call("GET", path, "", reader, 200); n["recipe"] != nil {
		t.Fatal(n)
	}
	call("POST", source+"/notes", publish(6, `,"recipe_id":"`+dish+`"`), author, 404)
	call("POST", source+"/notes", publish(6, `,"meal_id":"`+mealID+`"`), author, 201)
	if _, err := a.db.Exec("UPDATE note SET hidden_at=UTC_TIMESTAMP() WHERE id=?", nid); err != nil {
		t.Fatal(err)
	}
	call("GET", path, "", reader, 404)
	call("POST", importPath, "{}", reader, 404)
	if p := call("GET", "/notes?feed=mine&q="+url.QueryEscape("青椒炒蛋"), "", author, 200); len(p["items"].([]any)) != 0 {
		t.Fatal(p)
	}
	if p := call("GET", "/notes?feed=mine&channel=主食", "", author, 200); len(p["items"].([]any)) != 0 {
		t.Fatal(p)
	}
	if p := call("GET", "/notes?feed=favorites", "", member, 200); len(p["items"].([]any)) != 0 {
		t.Fatal(p)
	}
}
