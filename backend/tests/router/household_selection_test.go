package router_test

import "testing"

func TestRestoreHousehold(t *testing.T) {
	a := integration(t)
	u, access := a.user()
	_, other := a.user()
	create := func(token string) string {
		st, r := a.call("POST", "/households", `{"name":"厨房","display_name":"家人"}`, token)
		if st != 201 {
			t.Fatal(r)
		}
		return r["data"].(map[string]any)["id"].(string)
	}
	first, second := create(access), create(other)
	if _, err := a.db.Exec("INSERT INTO household_member(household_id,user_id,display_name) VALUES(?,?,'我')", second, u); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.call("PUT", "/households/"+second+"/selection", "", access); st != 200 {
		t.Fatal(st)
	}
	check := func(id string) {
		st, r := a.call("GET", "/households/current", "", access)
		if st != 200 || r["data"].(map[string]any)["id"] != id {
			t.Fatal(r)
		}
	}
	check(second)
	if _, err := a.db.Exec("UPDATE household_member SET left_at=UTC_TIMESTAMP(6) WHERE household_id=? AND user_id=?", second, u); err != nil {
		t.Fatal(err)
	}
	check(first)
}
