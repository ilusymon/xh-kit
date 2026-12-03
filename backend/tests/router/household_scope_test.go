package router_test

import "testing"

func TestHouseholdScope(t *testing.T) {
	a := integration(t)
	own, access := a.user()
	foreign, other := a.user()
	path := func(token string) string {
		status, r := a.call("POST", "/households", `{"name":"家","display_name":"家人"}`, token)
		if status != 201 {
			t.Fatal(r)
		}
		return "/households/" + r["data"].(map[string]any)["id"].(string)
	}
	home := path(access)
	away := path(other)
	for _, tc := range []struct {
		path, token string
		status      int
	}{
		{home + "/members/" + own, access, 200}, {away, access, 403}, {home + "/members/" + foreign, access, 404},
	} {
		if st, _ := a.call("GET", tc.path, "", tc.token); st != tc.status {
			t.Errorf("%s: got %d", tc.path, st)
		}
	}
	if _, err := a.db.Exec("UPDATE household_member SET left_at=UTC_TIMESTAMP(6) WHERE user_id=?", own); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.call("GET", home, "", access); st != 403 {
		t.Fatal(st)
	}
}
