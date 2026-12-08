package router_test

import (
	"fmt"
	"sync"
	"testing"
)

func TestRecipesAndMealArrangementsEndToEnd(t *testing.T) {
	a := integration(t)
	ownerID, ownerTok := a.user()
	memberID, memberTok := a.user()
	_, outsiderTok := a.user()

	// Create main household and invite member B; outsider creates separate household.
	st, hResp := a.call("POST", "/households", `{"name":"林家小灶","display_name":"妈妈"}`, ownerTok)
	if st != 201 {
		t.Fatal(hResp)
	}
	hid := hResp["data"].(map[string]any)["id"].(string)

	st, invResp := a.call("POST", "/households/"+hid+"/invites", "", ownerTok)
	if st != 201 {
		t.Fatal(invResp)
	}
	invToken := invResp["data"].(map[string]any)["token"].(string)
	if st, r := a.call("POST", "/invites/"+invToken+"/memberships", `{"display_name":"爸爸"}`, memberTok); st != 201 {
		t.Fatal(r)
	}

	st, outHomeResp := a.call("POST", "/households", `{"name":"邻家厨房","display_name":"阿杰"}`, outsiderTok)
	if st != 201 {
		t.Fatal(outHomeResp)
	}
	outHid := outHomeResp["data"].(map[string]any)["id"].(string)

	// R15: Create recipe with idempotent retry & conflict detection.
	const req1 = "11111111-1111-4111-8111-111111111111"
	hsrBody := fmt.Sprintf(`{
		"request_id": %q,
		"name": "红烧肉",
		"specialty_user_id": %q,
		"category": "荤菜",
		"difficulty": "中等",
		"base_servings": 3,
		"cover_key": "hsr",
		"cooking_note": "加热水炖",
		"ingredients": [{"name": "五花肉", "quantity": 450, "unit": "克"}, {"name": "冰糖", "quantity_text": "适量", "unit": ""}],
		"steps": [{"instruction": "焯水", "heat": "中火", "minutes": 5}, {"instruction": "小火慢炖", "heat": "小火", "minutes": 50, "tip": "别开盖"}]
	}`, req1, ownerID)

	st, r1 := a.call("POST", "/households/"+hid+"/recipes", hsrBody, ownerTok)
	if st != 201 {
		t.Fatalf("create recipe: %d %v", st, r1)
	}
	hsrID := r1["data"].(map[string]any)["id"].(string)
	firstTrace := r1["trace_id"].(string)

	// Retry same request_id + same body -> 201 with same recipe ID and fresh trace_id.
	st, r1Retry := a.call("POST", "/households/"+hid+"/recipes", hsrBody, ownerTok)
	if st != 201 || r1Retry["data"].(map[string]any)["id"] != hsrID || r1Retry["trace_id"] == firstTrace {
		t.Fatalf("idempotent retry mismatch: %d %v", st, r1Retry)
	}

	// Same request_id with different name -> 409 IDEMPOTENCY_CONFLICT.
	st, r1Conflict := a.call("POST", "/households/"+hid+"/recipes", fmt.Sprintf(`{
		"request_id": %q, "name": "糖醋排骨", "category": "荤菜", "difficulty": "中等", "base_servings": 3,
		"ingredients": [{"name": "排骨", "quantity": 500, "unit": "g"}],
		"steps": [{"instruction": "炖", "heat": "小火", "minutes": 25}]
	}`, req1), ownerTok)
	if st != 409 || r1Conflict["code"] != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d %v", st, r1Conflict)
	}

	// Duplicate live recipe name -> 409 RECIPE_NAME_TAKEN.
	st, dupResp := a.call("POST", "/households/"+hid+"/recipes", `{
		"request_id": "22222222-2222-4222-8222-222222222222",
		"name": "红烧肉", "category": "荤菜", "difficulty": "简单", "base_servings": 3,
		"ingredients": [{"name": "五花肉", "quantity": 300, "unit": "g"}],
		"steps": [{"instruction": "炒", "heat": "大火", "minutes": 10}]
	}`, memberTok)
	if st != 409 || dupResp["code"] != "RECIPE_NAME_TAKEN" {
		t.Fatalf("expected 409 RECIPE_NAME_TAKEN, got %d %v", st, dupResp)
	}

	// Add a second recipe (素菜) by member B so household initially has 2 recipes for R22 check.
	st, r2 := a.call("POST", "/households/"+hid+"/recipes", fmt.Sprintf(`{
		"request_id": "33333333-3333-4333-8333-333333333333",
		"name": "蒜蓉西兰花", "specialty_user_id": %q, "category": "素菜", "difficulty": "简单", "base_servings": 3,
		"ingredients": [{"name": "西兰花", "quantity": 1, "unit": "颗"}, {"name": "蒜", "quantity": 5, "unit": "瓣"}],
		"steps": [{"instruction": "焯水快炒", "heat": "大火", "minutes": 6}]
	}`, memberID), memberTok)
	if st != 201 {
		t.Fatal(r2)
	}
	vegID := r2["data"].(map[string]any)["id"].(string)

	// R16: Scaling 3 -> 6 servings returns 900 克 & keeps 适量, while stored base_servings remains 3.
	st, detailScaled := a.call("GET", "/households/"+hid+"/recipes/"+hsrID+"?servings=6", "", memberTok)
	if st != 200 {
		t.Fatal(detailScaled)
	}
	dData := detailScaled["data"].(map[string]any)
	ings := dData["ingredients"].([]any)
	if ings[0].(map[string]any)["display_amount"] != "900" || ings[1].(map[string]any)["display_amount"] != "适量" {
		t.Fatalf("unexpected scaled amounts: %v", ings)
	}
	st, detailRaw := a.call("GET", "/households/"+hid+"/recipes/"+hsrID, "", memberTok)
	if st != 200 || detailRaw["data"].(map[string]any)["base_servings"].(float64) != 3 {
		t.Fatalf("base_servings mutated: %v", detailRaw)
	}

	// Cross-household permissions: outsider gets 403 on hid, and 404 when querying hsrID under outHid.
	if st, _ := a.call("GET", "/households/"+hid+"/recipes/"+hsrID, "", outsiderTok); st != 403 {
		t.Fatalf("expected 403 for outsider, got %d", st)
	}
	if st, _ := a.call("GET", "/households/"+outHid+"/recipes/"+hsrID, "", outsiderTok); st != 404 {
		t.Fatalf("expected 404 on cross-household recipe ID, got %d", st)
	}

	// R17: Search by name, specialty display name ("爸爸"), and ingredient ("五花肉").
	for _, q := range []string{"红烧", "爸爸", "五花肉"} {
		st, sr := a.call("GET", "/households/"+hid+"/recipes?q="+q, "", memberTok)
		if st != 200 || len(sr["data"].(map[string]any)["items"].([]any)) != 1 {
			t.Fatalf("search %q failed: %d %v", q, st, sr)
		}
	}

	// R18: Edit recipe with optimistic lock & stale revision conflict.
	st, edited := a.call("PUT", "/households/"+hid+"/recipes/"+hsrID, fmt.Sprintf(`{
		"revision": 1, "name": "红烧肉", "specialty_user_id": %q, "category": "荤菜", "difficulty": "中等", "base_servings": 3,
		"ingredients": [{"name": "五花肉", "quantity": 500, "unit": "克"}],
		"steps": [{"instruction": "焯水", "heat": "中火", "minutes": 5}, {"instruction": "慢炖收汁", "heat": "小火", "minutes": 55}]
	}`, ownerID), ownerTok)
	if st != 200 || edited["data"].(map[string]any)["revision"].(float64) != 2 {
		t.Fatalf("expected revision 2, got %d %v", st, edited)
	}
	st, staleEdit := a.call("PUT", "/households/"+hid+"/recipes/"+hsrID, fmt.Sprintf(`{
		"revision": 1, "name": "红烧肉", "specialty_user_id": %q, "category": "荤菜", "difficulty": "简单", "base_servings": 3,
		"ingredients": [{"name": "五花肉", "quantity": 300, "unit": "克"}],
		"steps": [{"instruction": "快炒", "heat": "大火", "minutes": 10}]
	}`, ownerID), memberTok)
	if st != 409 || staleEdit["code"] != "REVISION_CONFLICT" {
		t.Fatalf("expected 409 REVISION_CONFLICT, got %d %v", st, staleEdit)
	}

	// R19: Per-user isolated favorites & idempotent target state.
	for i := 0; i < 2; i++ {
		if st, r := a.call("PUT", "/households/"+hid+"/recipes/"+hsrID+"/favorite", `{"favorited":true}`, ownerTok); st != 200 {
			t.Fatal(r)
		}
	}
	st, ownerFavs := a.call("GET", "/households/"+hid+"/favorite-recipes", "", ownerTok)
	stB, memberFavs := a.call("GET", "/households/"+hid+"/favorite-recipes", "", memberTok)
	if st != 200 || stB != 200 ||
		len(ownerFavs["data"].(map[string]any)["items"].([]any)) != 1 ||
		len(memberFavs["data"].(map[string]any)["items"].([]any)) != 0 {
		t.Fatalf("favorites not isolated: owner=%v member=%v", ownerFavs, memberFavs)
	}

	// R22: Randomize when household has only 2 recipes -> returns 2 unique dishes; then add soup & staple -> returns 3 unique dishes.
	st, rand2 := a.call("POST", "/households/"+hid+"/draft/random", "", ownerTok)
	if st != 200 || len(rand2["data"].(map[string]any)["dishes"].([]any)) != 2 {
		t.Fatalf("random with 2 recipes: %d %v", st, rand2)
	}
	st, r3 := a.call("POST", "/households/"+hid+"/recipes", `{
		"request_id": "44444444-4444-4444-8444-444444444444",
		"name": "海带鸡蛋汤", "category": "汤", "difficulty": "简单", "base_servings": 3,
		"ingredients": [{"name": "海带", "quantity": 1, "unit": "把"}, {"name": "鸡蛋", "quantity": 2, "unit": "个"}],
		"steps": [{"instruction": "煮汤", "heat": "中火", "minutes": 10}]
	}`, ownerTok)
	if st != 201 {
		t.Fatal(r3)
	}
	soupID := r3["data"].(map[string]any)["id"].(string)

	st, rand3 := a.call("POST", "/households/"+hid+"/draft/random", "", memberTok)
	if st != 200 || len(rand3["data"].(map[string]any)["dishes"].([]any)) != 3 {
		t.Fatalf("random with 3 categories: %d %v", st, rand3)
	}

	// R21: Clear draft, then A & B concurrently add same dish -> only 1 row; repeated remove does not re-add.
	if st, r := a.call("DELETE", "/households/"+hid+"/draft/dishes", "", ownerTok); st != 200 {
		t.Fatal(r)
	}
	var wg sync.WaitGroup
	for _, tok := range []string{ownerTok, memberTok} {
		wg.Add(1)
		go func(access string) {
			defer wg.Done()
			if s, resp := a.call("PUT", "/households/"+hid+"/draft/dishes/"+hsrID, `{"selected":true}`, access); s != 200 {
				t.Errorf("concurrent add failed: %d %v", s, resp)
			}
		}(tok)
	}
	wg.Wait()

	st, draftAfterAdd := a.call("GET", "/households/"+hid+"/draft", "", memberTok)
	if st != 200 || len(draftAfterAdd["data"].(map[string]any)["dishes"].([]any)) != 1 {
		t.Fatalf("expected single dish row after concurrent add: %v", draftAfterAdd)
	}
	// Add vegID by member B, then delete vegID twice -> stays at 1 dish (hsrID).
	if st, r := a.call("PUT", "/households/"+hid+"/draft/dishes/"+vegID, `{"selected":true}`, memberTok); st != 200 {
		t.Fatal(r)
	}
	for i := 0; i < 2; i++ {
		if st, r := a.call("DELETE", "/households/"+hid+"/draft/dishes/"+vegID, "", memberTok); st != 200 {
			t.Fatal(r)
		}
	}
	st, draftReady := a.call("GET", "/households/"+hid+"/draft", "", ownerTok)
	draftObj := draftReady["data"].(map[string]any)
	draftID := draftObj["id"].(string)
	draftRev := int64(draftObj["revision"].(float64))
	if len(draftObj["dishes"].([]any)) != 1 {
		t.Fatalf("expected 1 dish in draft, got %v", draftObj)
	}

	// R23: Stale revision fails without clearing draft; confirm lunch succeeds & retry returns same meal ID; empty draft returns EMPTY_DRAFT.
	st, staleConfirm := a.call("POST", "/households/"+hid+"/meals", fmt.Sprintf(`{
		"request_id": "55555555-5555-4555-8555-555555555555",
		"draft_id": %q, "revision": %d, "service_date": "2026-12-05", "meal_type": "lunch"
	}`, draftID, draftRev-1), ownerTok)
	if st != 409 || staleConfirm["code"] != "REVISION_CONFLICT" {
		t.Fatalf("expected 409 REVISION_CONFLICT, got %d %v", st, staleConfirm)
	}

	const confirmLunchReq = "66666666-6666-4666-8666-666666666666"
	confirmLunchBody := fmt.Sprintf(`{
		"request_id": %q, "draft_id": %q, "revision": %d, "service_date": "2026-12-05", "meal_type": "lunch"
	}`, confirmLunchReq, draftID, draftRev)
	st, lunchResp := a.call("POST", "/households/"+hid+"/meals", confirmLunchBody, ownerTok)
	if st != 201 {
		t.Fatalf("confirm lunch: %d %v", st, lunchResp)
	}
	lunchID := lunchResp["data"].(map[string]any)["id"].(string)

	// Retry confirmLunchReq -> returns same lunchID even though draft is now empty and at higher revision!
	st, lunchRetry := a.call("POST", "/households/"+hid+"/meals", confirmLunchBody, ownerTok)
	if st != 201 || lunchRetry["data"].(map[string]any)["id"] != lunchID {
		t.Fatalf("confirm retry mismatch: %d %v", st, lunchRetry)
	}

	// Confirming now-empty draft with current revision returns 409 EMPTY_DRAFT.
	_, emptyDraftResp := a.call("GET", "/households/"+hid+"/draft", "", ownerTok)
	emptyRev := int64(emptyDraftResp["data"].(map[string]any)["revision"].(float64))
	st, emptyConfirm := a.call("POST", "/households/"+hid+"/meals", fmt.Sprintf(`{
		"request_id": "77777777-7777-4777-8777-777777777777",
		"draft_id": %q, "revision": %d, "service_date": "2026-12-05", "meal_type": "dinner"
	}`, draftID, emptyRev), ownerTok)
	if st != 409 || emptyConfirm["code"] != "EMPTY_DRAFT" {
		t.Fatalf("expected 409 EMPTY_DRAFT, got %d %v", st, emptyConfirm)
	}

	// Pick soupID and confirm same-day dinner, then add vegID to next draft!
	_, dAfterSoup := a.call("PUT", "/households/"+hid+"/draft/dishes/"+soupID, `{"selected":true}`, memberTok)
	soupDraftRev := int64(dAfterSoup["data"].(map[string]any)["revision"].(float64))
	st, dinnerResp := a.call("POST", "/households/"+hid+"/meals", fmt.Sprintf(`{
		"request_id": "88888888-8888-4888-8888-888888888888",
		"draft_id": %q, "revision": %d, "service_date": "2026-12-05", "meal_type": "dinner"
	}`, draftID, soupDraftRev), memberTok)
	if st != 201 {
		t.Fatalf("confirm dinner: %d %v", st, dinnerResp)
	}
	dinnerID := dinnerResp["data"].(map[string]any)["id"].(string)

	// Start a new draft with vegID.
	if st, r := a.call("PUT", "/households/"+hid+"/draft/dishes/"+vegID, `{"selected":true}`, ownerTok); st != 200 {
		t.Fatal(r)
	}

	// R24: List meals returns lunch then dinner for 2026-12-05.
	st, listResp := a.call("GET", "/households/"+hid+"/meals", "", memberTok)
	if st != 200 {
		t.Fatal(listResp)
	}
	meals := listResp["data"].(map[string]any)["items"].([]any)
	if len(meals) != 2 ||
		meals[0].(map[string]any)["id"] != lunchID || meals[0].(map[string]any)["meal_type"] != "lunch" ||
		meals[1].(map[string]any)["id"] != dinnerID || meals[1].(map[string]any)["meal_type"] != "dinner" {
		t.Fatalf("unexpected meal schedule ordering: %v", meals)
	}

	// R25: Swap lunch dish (hsrID -> vegID + soupID); dinner and draft remain untouched; stale revision & completed meal rejected.
	st, updatedLunch := a.call("PUT", "/households/"+hid+"/meals/"+lunchID+"/dishes",
		fmt.Sprintf(`{"revision":1,"recipe_ids":[%q,%q]}`, vegID, soupID), memberTok)
	if st != 200 || updatedLunch["data"].(map[string]any)["revision"].(float64) != 2 ||
		updatedLunch["data"].(map[string]any)["dish_count"].(float64) != 2 {
		t.Fatalf("update lunch dishes failed: %d %v", st, updatedLunch)
	}
	// Stale revision 1 on lunch -> 409 REVISION_CONFLICT.
	st, staleLunch := a.call("PUT", "/households/"+hid+"/meals/"+lunchID+"/dishes",
		fmt.Sprintf(`{"revision":1,"recipe_ids":[%q]}`, hsrID), ownerTok)
	if st != 409 || staleLunch["code"] != "REVISION_CONFLICT" {
		t.Fatalf("expected 409 REVISION_CONFLICT on lunch, got %d %v", st, staleLunch)
	}

	// Verify dinner still has soupID and draft still has vegID.
	_, dinnerCheck := a.call("GET", "/households/"+hid+"/meals/"+dinnerID, "", ownerTok)
	_, draftCheck := a.call("GET", "/households/"+hid+"/draft", "", ownerTok)
	if dinnerCheck["data"].(map[string]any)["dishes"].([]any)[0].(map[string]any)["recipe_id"] != soupID ||
		draftCheck["data"].(map[string]any)["dishes"].([]any)[0].(map[string]any)["recipe_id"] != vegID {
		t.Fatalf("dinner or draft was mutated when editing lunch")
	}

	// Mark dinner completed in DB to verify R25 rejects editing a completed meal -> 409 MEAL_COMPLETED.
	if _, err := a.db.Exec("UPDATE meal SET status = 'completed', completed_at = GREATEST(UTC_TIMESTAMP(6), created_at) WHERE id = ?", dinnerID); err != nil {
		t.Fatal(err)
	}
	st, completedEdit := a.call("PUT", "/households/"+hid+"/meals/"+dinnerID+"/dishes",
		fmt.Sprintf(`{"revision":1,"recipe_ids":[%q]}`, hsrID), ownerTok)
	if st != 409 || completedEdit["code"] != "MEAL_COMPLETED" {
		t.Fatalf("expected 409 MEAL_COMPLETED, got %d %v", st, completedEdit)
	}
}

func TestPersonalKitchenEndToEnd(t *testing.T) {
	a := integration(t)
	_, soloTok := a.user()
	_, otherTok := a.user()

	// Before creating any family, /households/current is nil while /personal/kitchen lazily creates a personal kitchen.
	if st, r := a.call("GET", "/households/current", "", soloTok); st != 200 || r["data"] != nil {
		t.Fatalf("expected nil current household, got %d %v", st, r)
	}
	st, pk1 := a.call("GET", "/personal/kitchen", "", soloTok)
	if st != 200 {
		t.Fatalf("get personal kitchen: %d %v", st, pk1)
	}
	pkID := pk1["data"].(map[string]any)["id"].(string)
	st, pk2 := a.call("GET", "/personal/kitchen", "", soloTok)
	if st != 200 || pk2["data"].(map[string]any)["id"] != pkID {
		t.Fatalf("expected idempotent personal kitchen, got %d %v", st, pk2)
	}

	// Solo user can create recipe, pick into draft, and confirm a meal in personal kitchen.
	st, recResp := a.call("POST", "/households/"+pkID+"/recipes", `{
		"request_id": "99999999-9999-4999-8999-999999999999",
		"name": "一人食蛋炒饭", "category": "主食", "difficulty": "简单", "base_servings": 1,
		"ingredients": [{"name": "隔夜米饭", "quantity": 1, "unit": "碗"}, {"name": "鸡蛋", "quantity": 2, "unit": "个"}],
		"steps": [{"instruction": "猛火翻炒", "heat": "大火", "minutes": 5}]
	}`, soloTok)
	if st != 201 {
		t.Fatalf("create personal recipe: %d %v", st, recResp)
	}
	rid := recResp["data"].(map[string]any)["id"].(string)

	st, draftResp := a.call("PUT", "/households/"+pkID+"/draft/dishes/"+rid, `{"selected":true}`, soloTok)
	if st != 200 {
		t.Fatalf("add personal draft dish: %d %v", st, draftResp)
	}
	draftData := draftResp["data"].(map[string]any)
	st, mealResp := a.call("POST", "/households/"+pkID+"/meals", fmt.Sprintf(`{
		"request_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		"draft_id": %q, "revision": %d, "service_date": "2026-12-06", "meal_type": "dinner"
	}`, draftData["id"].(string), int64(draftData["revision"].(float64))), soloTok)
	if st != 201 {
		t.Fatalf("confirm personal meal: %d %v", st, mealResp)
	}

	// Other user cannot read solo user's personal kitchen; family-only endpoints reject personal kitchen ID.
	if st, _ := a.call("GET", "/households/"+pkID+"/recipes", "", otherTok); st != 403 {
		t.Fatalf("expected 403 for other user, got %d", st)
	}
	if st, _ := a.call("POST", "/households/"+pkID+"/invites", "", soloTok); st != 404 {
		t.Fatalf("expected 404 on personal kitchen invite, got %d", st)
	}
	if st, _ := a.call("DELETE", "/households/"+pkID, "", soloTok); st != 404 {
		t.Fatalf("expected 404 on dissolving personal kitchen, got %d", st)
	}

	// Solo user can still create their first real family cleanly via POST /households.
	if st, r := a.call("GET", "/households/current", "", soloTok); st != 200 || r["data"] != nil {
		t.Fatalf("expected nil current household after personal usage, got %d %v", st, r)
	}
	if st, r := a.call("POST", "/households", `{"name":"升级后的家","display_name":"小林"}`, soloTok); st != 201 {
		t.Fatalf("expected 201 creating real family after personal usage, got %d %v", st, r)
	}
}
