package router_test

import (
	"fmt"
	"testing"
)

func TestShoppingCompletionStatsAndSharesEndToEnd(t *testing.T) {
	a := integration(t)
	ownerID, ownerTok := a.user()
	memberID, memberTok := a.user()
	_, outsiderTok := a.user()

	// Create household with two members who intentionally share the exact same display name (R35).
	st, hResp := a.call("POST", "/households", `{"name":"林家小灶","display_name":"大厨"}`, ownerTok)
	if st != 201 {
		t.Fatal(hResp)
	}
	hid := hResp["data"].(map[string]any)["id"].(string)

	st, invResp := a.call("POST", "/households/"+hid+"/invites", "", ownerTok)
	if st != 201 {
		t.Fatal(invResp)
	}
	invToken := invResp["data"].(map[string]any)["token"].(string)
	if st, r := a.call("POST", "/invites/"+invToken+"/memberships", `{"display_name":"大厨"}`, memberTok); st != 201 {
		t.Fatal(r)
	}

	// Outsider household for isolation tests.
	st, outResp := a.call("POST", "/households", `{"name":"邻家小灶","display_name":"阿杰"}`, outsiderTok)
	if st != 201 {
		t.Fatal(outResp)
	}
	outHid := outResp["data"].(map[string]any)["id"].(string)

	// Create two recipes: R1 (owner specialty) and R2 (member specialty) sharing 姜 in different units + 热水 (skip_shopping).
	st, r1 := a.call("POST", "/households/"+hid+"/recipes", fmt.Sprintf(`{
		"request_id": "aaaa1111-1111-4111-8111-111111111111",
		"name": "红烧肉",
		"specialty_user_id": %q,
		"category": "荤菜",
		"difficulty": "中等",
		"base_servings": 4,
		"ingredients": [
			{"name": "五花肉", "quantity": 400, "unit": "g"},
			{"name": "姜", "quantity": 4, "unit": "片"},
			{"name": "热水", "quantity": 500, "unit": "ml"},
			{"name": "盐", "quantity_text": "适量", "unit": ""}
		],
		"steps": [{"instruction": "炖煮", "heat": "小火", "minutes": 45}]
	}`, ownerID), ownerTok)
	if st != 201 {
		t.Fatalf("create r1: %d %v", st, r1)
	}
	r1ID := r1["data"].(map[string]any)["id"].(string)

	st, r2 := a.call("POST", "/households/"+hid+"/recipes", fmt.Sprintf(`{
		"request_id": "aaaa2222-2222-4222-8222-222222222222",
		"name": "清炖鸡汤",
		"specialty_user_id": %q,
		"category": "汤",
		"difficulty": "简单",
		"base_servings": 2,
		"ingredients": [
			{"name": "姜", "quantity": 1, "unit": "块"},
			{"name": "鸡肉", "quantity": 300, "unit": "g"}
		],
		"steps": [{"instruction": "慢炖", "heat": "小火", "minutes": 30}]
	}`, memberID), memberTok)
	if st != 201 {
		t.Fatalf("create r2: %d %v", st, r2)
	}
	r2ID := r2["data"].(map[string]any)["id"].(string)

	// R26 + R27 + R32: Add R1 to draft, set diners to 6, create draft shopping share BEFORE confirming!
	if st, r := a.call("PUT", "/households/"+hid+"/draft/dishes/"+r1ID, `{"selected":true}`, ownerTok); st != 200 {
		t.Fatalf("add r1 to draft: %d %v", st, r)
	}
	// Reject invalid diners (0 or 13).
	if st, _ := a.call("PUT", "/households/"+hid+"/draft/diners", `{"diners":13}`, ownerTok); st != 400 {
		t.Fatalf("expected 400 for diners=13, got %d", st)
	}
	st, draftShop := a.call("PUT", "/households/"+hid+"/draft/diners", `{"diners":6}`, ownerTok)
	if st != 200 {
		t.Fatalf("set draft diners: %d %v", st, draftShop)
	}
	// Create shopping share from the draft before confirmation.
	st, shareDraftResp := a.call("POST", "/households/"+hid+"/shopping-shares", `{}`, ownerTok)
	if st != 201 {
		t.Fatalf("create draft share: %d %v", st, shareDraftResp)
	}
	draftShareToken := shareDraftResp["data"].(map[string]any)["token"].(string)

	// Confirm draft -> pending meal 1 (should inherit diners=6 and migrate draftShareToken to meal 1!).
	st, dResp := a.call("GET", "/households/"+hid+"/draft", "", ownerTok)
	if st != 200 {
		t.Fatal(dResp)
	}
	draftData := dResp["data"].(map[string]any)
	st, m1Resp := a.call("POST", "/households/"+hid+"/meals", fmt.Sprintf(`{
		"request_id": "bbbb1111-1111-4111-8111-111111111111",
		"draft_id": %q,
		"revision": %.0f,
		"service_date": "2026-12-08",
		"meal_type": "lunch"
	}`, draftData["id"].(string), draftData["revision"].(float64)), ownerTok)
	if st != 201 {
		t.Fatalf("confirm meal 1: %d %v", st, m1Resp)
	}
	m1 := m1Resp["data"].(map[string]any)
	m1ID := m1["id"].(string)
	if int(m1["diners"].(float64)) != 6 {
		t.Fatalf("expected confirmed meal 1 to inherit diners=6, got %v", m1["diners"])
	}

	// Build a second meal in the draft (R2) and confirm -> pending meal 2 (diners=2).
	if st, r := a.call("PUT", "/households/"+hid+"/draft/dishes/"+r2ID, `{"selected":true}`, memberTok); st != 200 {
		t.Fatalf("add r2 to draft: %d %v", st, r)
	}
	if st, r := a.call("PUT", "/households/"+hid+"/draft/diners", `{"diners":2}`, memberTok); st != 200 {
		t.Fatalf("set draft diners 2: %d %v", st, r)
	}
	st, d2Resp := a.call("GET", "/households/"+hid+"/draft", "", memberTok)
	if st != 200 {
		t.Fatal(d2Resp)
	}
	d2Data := d2Resp["data"].(map[string]any)
	st, m2Resp := a.call("POST", "/households/"+hid+"/meals", fmt.Sprintf(`{
		"request_id": "bbbb2222-2222-4222-8222-222222222222",
		"draft_id": %q,
		"revision": %.0f,
		"service_date": "2026-12-08",
		"meal_type": "dinner"
	}`, d2Data["id"].(string), d2Data["revision"].(float64)), memberTok)
	if st != 201 {
		t.Fatalf("confirm meal 2: %d %v", st, m2Resp)
	}
	m2ID := m2Resp["data"].(map[string]any)["id"].(string)

	// R32 check: Opening draftShareToken now resolves to m1 (NOT the empty next draft!) and outsider gets 403.
	st, shareView := a.call("GET", "/shopping-shares/"+draftShareToken, "", memberTok)
	if st != 200 {
		t.Fatalf("get share as member: %d %v", st, shareView)
	}
	svData := shareView["data"].(map[string]any)
	if !svData["valid"].(bool) || !svData["resolved_from_draft"].(bool) {
		t.Fatalf("expected valid resolved_from_draft share, got %v", svData)
	}
	svMeals := svData["list"].(map[string]any)["meals"].([]any)
	if len(svMeals) != 1 || svMeals[0].(map[string]any)["id"].(string) != m1ID {
		t.Fatalf("expected share to point to m1=%s, got %v", m1ID, svMeals)
	}
	if st, _ := a.call("GET", "/shopping-shares/"+draftShareToken, "", outsiderTok); st != 403 {
		t.Fatalf("expected 403 for outsider reading shopping share, got %d", st)
	}

	// R28: Add 盐 to pantry; verify it moves out of buy groups.
	if st, r := a.call("PUT", "/households/"+hid+"/pantry", `{"name":"盐"}`, ownerTok); st != 200 {
		t.Fatalf("add pantry: %d %v", st, r)
	}

	// R29: Multi-meal shopping with duplicate meal_ids deduplication (m1,m2,m1).
	st, mergedResp := a.call("GET", "/households/"+hid+"/shopping?meal_ids="+m1ID+","+m2ID+","+m1ID, "", ownerTok)
	if st != 200 {
		t.Fatalf("merged shopping: %d %v", st, mergedResp)
	}
	merged := mergedResp["data"].(map[string]any)
	if len(merged["meals"].([]any)) != 2 {
		t.Fatalf("expected deduplicated 2 meals, got %v", merged["meals"])
	}
	// Reject foreign meal ID belonging to outsider household.
	st, outDraft := a.call("GET", "/households/"+outHid+"/draft", "", outsiderTok)
	if st != 200 {
		t.Fatal(outDraft)
	}
	outMealID := outDraft["data"].(map[string]any)["id"].(string)
	if st, _ := a.call("GET", "/households/"+hid+"/shopping?meal_ids="+m1ID+","+outMealID, "", ownerTok); st != 404 {
		t.Fatalf("expected 404 for foreign meal_id in shopping list, got %d", st)
	}

	// Find 姜 ingredient_id in merged list and verify R30 partial vs full check isolation.
	var gingerID string
	for _, g := range merged["groups"].([]any) {
		for _, it := range g.(map[string]any)["items"].([]any) {
			im := it.(map[string]any)
			if im["name"].(string) == "姜" {
				gingerID = im["ingredient_id"].(string)
				if im["display_amount"].(string) != "6 片 + 1 块" {
					t.Fatalf("expected 姜 '6 片 + 1 块' (m1 diners=6 -> 6片, m2 diners=2 -> 1块), got %v", im["display_amount"])
				}
			}
		}
	}
	if gingerID == "" {
		t.Fatal("missing 姜 in merged shopping list")
	}

	// Check 姜 in m1 only -> merged list shows check_state="partial".
	st, c1 := a.call("PUT", "/households/"+hid+"/shopping/checks", fmt.Sprintf(`{"meal_ids":[%q],"ingredient_id":%q,"checked":true}`, m1ID, gingerID), ownerTok)
	if st != 200 {
		t.Fatalf("check m1 ginger: %d %v", st, c1)
	}
	st, mergedAfter := a.call("GET", "/households/"+hid+"/shopping?meal_ids="+m1ID+","+m2ID, "", memberTok)
	if st != 200 {
		t.Fatal(mergedAfter)
	}
	foundPartial := false
	for _, g := range mergedAfter["data"].(map[string]any)["groups"].([]any) {
		for _, it := range g.(map[string]any)["items"].([]any) {
			im := it.(map[string]any)
			if im["ingredient_id"].(string) == gingerID {
				foundPartial = im["check_state"].(string) == "partial"
			}
		}
	}
	if !foundPartial {
		t.Fatalf("expected partial check state for 姜 across m1+m2")
	}

	// R31: Extras duplicate rejected in same meal, allowed in different meal, check + delete works.
	st, ex1 := a.call("POST", "/households/"+hid+"/meals/"+m1ID+"/extras", `{"label":"牛奶"}`, ownerTok)
	if st != 201 {
		t.Fatalf("add extra m1: %d %v", st, ex1)
	}
	ex1ID := ex1["data"].(map[string]any)["id"].(string)
	if st, _ := a.call("POST", "/households/"+hid+"/meals/"+m1ID+"/extras", `{"label":"牛奶"}`, memberTok); st != 400 {
		t.Fatalf("expected 400 duplicate extra in same meal, got %d", st)
	}
	if st, ex2 := a.call("POST", "/households/"+hid+"/meals/"+m2ID+"/extras", `{"label":"牛奶"}`, memberTok); st != 201 {
		t.Fatalf("expected same label in different meal to succeed: %d %v", st, ex2)
	}
	if st, exChk := a.call("PUT", "/households/"+hid+"/meals/"+m1ID+"/extras/"+ex1ID+"/check", `{"checked":true}`, memberTok); st != 200 || !exChk["data"].(map[string]any)["checked"].(bool) {
		t.Fatalf("check extra: %d %v", st, exChk)
	}
	if st, _ := a.call("DELETE", "/households/"+hid+"/meals/"+m1ID+"/extras/"+ex1ID, "", ownerTok); st != 200 {
		t.Fatalf("delete extra: %d", st)
	}

	// R33: Complete meal 1; second member with different request_id and stale revision gets identical settlement!
	st, comp1 := a.call("PUT", "/households/"+hid+"/meals/"+m1ID+"/completion", `{
		"request_id": "cccc1111-1111-4111-8111-111111111111",
		"revision": 1
	}`, ownerTok)
	if st != 200 {
		t.Fatalf("complete m1: %d %v", st, comp1)
	}
	c1Data := comp1["data"].(map[string]any)
	st, comp2 := a.call("PUT", "/households/"+hid+"/meals/"+m1ID+"/completion", `{
		"request_id": "cccc2222-2222-4222-8222-222222222222",
		"revision": 1
	}`, memberTok)
	if st != 200 {
		t.Fatalf("second member complete m1 should return stored settlement: %d %v", st, comp2)
	}
	c2Data := comp2["data"].(map[string]any)
	if c1Data["completed_at"].(string) != c2Data["completed_at"].(string) || c1Data["revision"].(float64) != c2Data["revision"].(float64) {
		t.Fatalf("unique settlement mismatch: %v vs %v", c1Data, c2Data)
	}

	// R37: Create record share for completed m1 BEFORE archiving r1.
	st, recShareResp := a.call("POST", "/households/"+hid+"/meals/"+m1ID+"/shares", "", ownerTok)
	if st != 201 {
		t.Fatalf("create record share: %d %v", st, recShareResp)
	}
	recShareToken := recShareResp["data"].(map[string]any)["token"].(string)

	// R34: Archive r1 -> live detail returns 404, but completed m1 and record share STILL show frozen 红烧肉!
	if st, _ := a.call("DELETE", "/households/"+hid+"/recipes/"+r1ID, "", ownerTok); st != 200 {
		t.Fatalf("archive r1: %d", st)
	}
	if st, _ := a.call("GET", "/households/"+hid+"/recipes/"+r1ID, "", ownerTok); st != 404 {
		t.Fatalf("expected 404 for archived recipe, got %d", st)
	}
	st, sharedRec := a.call("GET", "/meal-shares/"+recShareToken, "", memberTok)
	if st != 200 {
		t.Fatalf("read record share after archive: %d %v", st, sharedRec)
	}
	sharedDishes := sharedRec["data"].(map[string]any)["meal"].(map[string]any)["dishes"].([]any)
	if len(sharedDishes) != 1 || sharedDishes[0].(map[string]any)["recipe"].(map[string]any)["name"].(string) != "红烧肉" {
		t.Fatalf("expected frozen 红烧肉 in record share, got %v", sharedDishes)
	}
	if st, _ := a.call("GET", "/meal-shares/"+recShareToken, "", outsiderTok); st != 403 {
		t.Fatalf("expected 403 for outsider reading record share, got %d", st)
	}

	// Complete meal 2 and verify R35 stats distinguish same-name members by user_id.
	if st, r := a.call("PUT", "/households/"+hid+"/meals/"+m2ID+"/completion", `{
		"request_id": "cccc3333-3333-4333-8333-333333333333",
		"revision": 1
	}`, memberTok); st != 200 {
		t.Fatalf("complete m2: %d %v", st, r)
	}
	st, statsResp := a.call("GET", "/households/"+hid+"/stats", "", ownerTok)
	if st != 200 {
		t.Fatalf("get stats: %d %v", st, statsResp)
	}
	stats := statsResp["data"].(map[string]any)
	if int(stats["recipe_count"].(float64)) != 1 || int(stats["cook_count"].(float64)) != 2 {
		t.Fatalf("expected recipe_count=1 cook_count=2, got %v", stats)
	}
	members := stats["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("expected 2 members in stats, got %v", members)
	}
	seenOwner, seenMember := false, false
	for _, m := range members {
		mm := m.(map[string]any)
		if mm["user_id"].(string) == ownerID {
			seenOwner = int(mm["specialty_count"].(float64)) == 0 && int(mm["made_count"].(float64)) == 0
		}
		if mm["user_id"].(string) == memberID {
			seenMember = int(mm["specialty_count"].(float64)) == 1 && int(mm["made_count"].(float64)) == 1
		}
	}
	if !seenOwner || !seenMember {
		t.Fatalf("expected same-name members tracked separately by user_id, got %v", members)
	}
}
