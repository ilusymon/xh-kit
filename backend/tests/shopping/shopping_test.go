package shopping_test

import (
	"testing"

	"xh_kit/backend/internal/shopping"
)

func f64(v float64) *float64 { return &v }

func TestBuildListSingleAndMultiMealMerging(t *testing.T) {
	meals := []shopping.MealSummary{
		{ID: "501", Status: "pending", Diners: 4, DishCount: 2},
		{ID: "502", Status: "pending", Diners: 2, DishCount: 1},
	}
	demands := []shopping.DemandLine{
		// Water must be skipped (R26)
		{MealID: "501", Diners: 4, DishName: "红烧肉", BaseServings: 4, IngredientID: "1", Name: "热水", ShopCategory: "其他", SkipShopping: true, Quantity: f64(300), Unit: "ml"},
		// Same ingredient across meals with different units must stay separate (R29): 4 片 + 1 块
		{MealID: "501", Diners: 4, DishName: "红烧肉", BaseServings: 4, IngredientID: "2", Name: "姜", ShopCategory: "蔬菜豆制品", Quantity: f64(4), Unit: "片"},
		{MealID: "502", Diners: 2, DishName: "清炖鸡汤", BaseServings: 2, IngredientID: "2", Name: "姜", ShopCategory: "蔬菜豆制品", Quantity: f64(1), Unit: "块"},
		// Raw sum before rounding: 45g + 45g = 90g (ceil to 5 -> 90g, NOT 50g + 50g = 100g)
		{MealID: "501", Diners: 4, DishName: "炒青菜", BaseServings: 4, IngredientID: "3", Name: "蒜蓉", ShopCategory: "蔬菜豆制品", Quantity: f64(45), Unit: "g"},
		{MealID: "502", Diners: 2, DishName: "凉拌黄瓜", BaseServings: 2, IngredientID: "3", Name: "蒜蓉", ShopCategory: "蔬菜豆制品", Quantity: f64(45), Unit: "g"},
		// Pantry item should be separated out (R28)
		{MealID: "501", Diners: 4, DishName: "红烧肉", BaseServings: 4, IngredientID: "4", Name: "盐", ShopCategory: "调料", QuantityText: "适量", Unit: ""},
		// Condiment numeric quantity gets "用 " prefix
		{MealID: "501", Diners: 4, DishName: "红烧肉", BaseServings: 4, IngredientID: "5", Name: "生抽", ShopCategory: "调料", Quantity: f64(2), Unit: "勺"},
	}

	pantryIDs := map[string]bool{"4": true}
	checked := map[string]map[string]bool{
		"2": {"501": true},              // checked in 501 only -> partial
		"3": {"501": true, "502": true}, // checked in both -> all
	}
	extras := []shopping.Extra{
		{ID: "901", MealID: "501", Label: "牛奶", Checked: false},
		{ID: "902", MealID: "502", Label: "牛奶", Checked: true},
	}

	list := shopping.BuildList("10", "林家小灶", meals, demands, pantryIDs, []string{"盐"}, checked, extras)

	if list.UniformDiners {
		t.Fatalf("expected UniformDiners=false for diners 4 and 2")
	}
	if len(list.PantryItems) != 1 || list.PantryItems[0].Name != "盐" {
		t.Fatalf("expected 1 pantry item 盐, got %+v", list.PantryItems)
	}
	// Total buy items = 3 auto (姜, 蒜蓉, 生抽) + 2 extras = 5
	// Done = 1 auto (蒜蓉 check_state=all) + 1 extra (902) = 2
	if list.Total != 5 || list.Done != 2 || list.Left != 3 {
		t.Fatalf("unexpected counts total=%d done=%d left=%d", list.Total, list.Done, list.Left)
	}

	byName := make(map[string]shopping.Item)
	for _, g := range list.Groups {
		for _, it := range g.Items {
			byName[it.Name] = it
		}
	}
	if _, hasWater := byName["热水"]; hasWater {
		t.Fatal("expected skip_shopping ingredient to be excluded")
	}
	ginger := byName["姜"]
	if ginger.DisplayAmount != "4 片 + 1 块" {
		t.Fatalf("expected separate units '4 片 + 1 块', got %q", ginger.DisplayAmount)
	}
	if ginger.CheckState != shopping.CheckPartial || ginger.Checked {
		t.Fatalf("expected ginger CheckState=partial Checked=false, got %s %v", ginger.CheckState, ginger.Checked)
	}
	garlic := byName["蒜蓉"]
	if garlic.DisplayAmount != "90g" || garlic.CheckState != shopping.CheckAll || !garlic.Checked {
		t.Fatalf("expected garlic 90g all/true, got %+v", garlic)
	}
	soy := byName["生抽"]
	if soy.DisplayAmount != "用 2 勺" || soy.CheckState != shopping.CheckNone {
		t.Fatalf("expected 生抽 '用 2 勺' none, got %+v", soy)
	}
}

func TestRoundShopAmountAndDeduplicateIDs(t *testing.T) {
	cases := []struct {
		val       float64
		unit      string
		condiment bool
		want      string
	}{
		{450, "克", false, "450克"},
		{456, "g", false, "460g"},
		{12, "ml", false, "15ml"},
		{1.4, "个", false, "1 个"},
		{1.6, "个", false, "2 个"},
		{0.3, "勺", true, "用 ½ 勺"},
		{1.5, "勺", true, "用 1½ 勺"},
	}
	for _, tc := range cases {
		if got := shopping.RoundShopAmount(tc.val, tc.unit, tc.condiment); got != tc.want {
			t.Fatalf("RoundShopAmount(%v,%q,%v) = %q, want %q", tc.val, tc.unit, tc.condiment, got, tc.want)
		}
	}

	got := shopping.DeduplicateIDs([]string{"501", "502", "501", " ", "502", "503"})
	if len(got) != 3 || got[0] != "501" || got[1] != "502" || got[2] != "503" {
		t.Fatalf("unexpected dedup: %v", got)
	}
}
