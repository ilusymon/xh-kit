package api

import (
	"fmt"
	"sync"
	"testing"
)

func TestInviteJoinAndExpiry(t *testing.T) {
	a := integration(t)
	_, owner := a.user()
	guest, access := a.user()
	_, r := a.call("POST", "/households", `{"name":"厨房","display_name":"小林"}`, owner)
	id := r["data"].(map[string]any)["id"].(string)
	st, r := a.call("POST", "/households/"+id+"/invites", "", owner)
	if st != 201 {
		t.Fatal(r)
	}
	inv := r["data"].(map[string]any)
	if inv["inviter_name"] != "小林" || inv["household_name"] != "厨房" {
		t.Fatal("card content")
	}
	value := inv["token"].(string)
	body := fmt.Sprintf(`{"token":"%s","display_name":"小林"}`, value)
	if st, _ := a.call("POST", "/invites/preview", body, access); st != 200 {
		t.Fatal(st)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); st, _ := a.call("POST", "/invites/join", body, access); codes <- st }()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[200] != 1 || counts[201] != 1 {
		t.Fatal(counts)
	}
	if st, r := a.call("GET", "/households/"+id+"/members", "", access); st != 200 || len(r["data"].(map[string]any)["items"].([]any)) != 2 {
		t.Fatal(r)
	}
	var n int
	if err := a.db.Get(&n, "SELECT COUNT(*) FROM household_member WHERE household_id=? AND user_id=? AND left_at IS NULL", id, guest); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	for _, stmt := range []string{
		"UPDATE household_invite SET revoked_at=UTC_TIMESTAMP(6) WHERE token_hash=?",
		"UPDATE household_invite SET revoked_at=NULL,created_at=UTC_TIMESTAMP()-INTERVAL 2 DAY,expires_at=UTC_TIMESTAMP()-INTERVAL 1 DAY WHERE token_hash=?",
	} {
		if _, err := a.db.Exec(stmt, digest(value)); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/invites/preview", "/invites/join"} {
			if st, r := a.call("POST", path, body, access); st != 410 || r["code"] != "INVITE_INVALID" {
				t.Fatal(r)
			}
		}
	}
}
