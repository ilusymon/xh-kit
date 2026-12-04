package router_test

import "testing"

func TestLeaveAndDissolveHousehold(t *testing.T) {
	a := integration(t)
	ownerID, ownerAccess := a.user()
	_, memberAccess := a.user()
	_, thirdAccess := a.user()

	// Member starts with their own backup household so leaving falls back cleanly.
	st, backupResp := a.call("POST", "/households", `{"name":"备用小灶","display_name":"阿青"}`, memberAccess)
	if st != 201 {
		t.Fatal(backupResp)
	}
	backupID := backupResp["data"].(map[string]any)["id"].(string)

	// Owner creates main household.
	st, mainResp := a.call("POST", "/households", `{"name":"林家小灶","display_name":"小林"}`, ownerAccess)
	if st != 201 {
		t.Fatal(mainResp)
	}
	mainData := mainResp["data"].(map[string]any)
	mainID := mainData["id"].(string)
	if mainData["owner_id"] != ownerID {
		t.Fatalf("owner_id = %v, want %s", mainData["owner_id"], ownerID)
	}

	// Owner cannot leave without dissolving.
	if st, r := a.call("DELETE", "/households/"+mainID+"/members/current", "", ownerAccess); st != 409 || r["code"] != "HOUSEHOLD_OWNER_CANNOT_LEAVE" {
		t.Fatalf("expected 409 HOUSEHOLD_OWNER_CANNOT_LEAVE, got %d %v", st, r)
	}

	// Invite member & third user.
	st, invResp := a.call("POST", "/households/"+mainID+"/invites", "", ownerAccess)
	if st != 201 {
		t.Fatal(invResp)
	}
	ownerInvite := invResp["data"].(map[string]any)["token"].(string)

	if st, r := a.call("POST", "/invites/"+ownerInvite+"/memberships", `{"display_name":"阿青"}`, memberAccess); st != 201 {
		t.Fatal(r)
	}
	if st, r := a.call("POST", "/invites/"+ownerInvite+"/memberships", `{"display_name":"外婆"}`, thirdAccess); st != 201 {
		t.Fatal(r)
	}

	// Non-owner member creates an invite, tries to dissolve (rejected), then leaves.
	st, memberInvResp := a.call("POST", "/households/"+mainID+"/invites", "", memberAccess)
	if st != 201 {
		t.Fatal(memberInvResp)
	}
	memberInvite := memberInvResp["data"].(map[string]any)["token"].(string)

	if st, r := a.call("DELETE", "/households/"+mainID, "", memberAccess); st != 403 || r["code"] != "HOUSEHOLD_OWNER_REQUIRED" {
		t.Fatalf("expected 403 HOUSEHOLD_OWNER_REQUIRED, got %d %v", st, r)
	}
	if st, r := a.call("DELETE", "/households/"+mainID+"/members/current", "", memberAccess); st != 200 || r["data"] != nil {
		t.Fatalf("expected 200 on leave, got %d %v", st, r)
	}
	if st, r := a.call("GET", "/invites/"+memberInvite, "", thirdAccess); st != 410 || r["code"] != "INVITE_INVALID" {
		t.Fatalf("expected leaving member invite to become 410, got %d %v", st, r)
	}
	if st, r := a.call("GET", "/households/current", "", memberAccess); st != 200 || r["data"].(map[string]any)["id"] != backupID {
		t.Fatalf("expected fallback to backup household %s, got %v", backupID, r)
	}
	if st, _ := a.call("GET", "/households/"+mainID, "", memberAccess); st != 403 {
		t.Fatalf("expected 403 after leaving, got %d", st)
	}

	// Owner dissolves main household: removes all remaining members and invalidates invites.
	if st, r := a.call("DELETE", "/households/"+mainID, "", ownerAccess); st != 200 || r["data"] != nil {
		t.Fatalf("expected 200 on dissolve, got %d %v", st, r)
	}
	if st, r := a.call("GET", "/invites/"+ownerInvite, "", memberAccess); st != 410 || r["code"] != "INVITE_INVALID" {
		t.Fatalf("expected dissolved household invite to become 410, got %d %v", st, r)
	}
	for _, tok := range []string{ownerAccess, thirdAccess} {
		if st, r := a.call("GET", "/households/current", "", tok); st != 200 || r["data"] != nil {
			t.Fatalf("expected nil current household after dissolve, got %d %v", st, r)
		}
		if st, _ := a.call("GET", "/households/"+mainID, "", tok); st != 403 {
			t.Fatalf("expected 403 on dissolved household, got %d", st)
		}
	}
	// Owner can create a new household after dissolving the previous one.
	if st, r := a.call("POST", "/households", `{"name":"新厨房","display_name":"小林"}`, ownerAccess); st != 201 {
		t.Fatalf("expected owner to create new household after dissolve, got %d %v", st, r)
	}
}
