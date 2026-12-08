package shopping

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	CheckNone    = "none"
	CheckPartial = "partial"
	CheckAll     = "all"
)

var categoryOrder = []string{"肉禽蛋", "蔬菜豆制品", "主食干货", "调料", "其他"}

var countableUnits = map[string]bool{
	"个": true, "根": true, "条": true, "只": true, "颗": true, "瓣": true,
	"片": true, "盒": true, "把": true, "块": true, "小把": true, "张": true,
	"小片": true, "袋": true,
}

// MealSummary describes one meal included in a shopping list calculation.
type MealSummary struct {
	ID          string  `json:"id"`
	ServiceDate *string `json:"service_date"`
	MealType    *string `json:"meal_type"`
	Status      string  `json:"status"`
	Diners      int     `json:"diners"`
	DishCount   int     `json:"dish_count"`
}

// AmountPart represents the summed requirement for one unit of an ingredient.
type AmountPart struct {
	Unit     string   `json:"unit"`
	Quantity *float64 `json:"quantity,omitempty"`
	Texts    []string `json:"texts,omitempty"`
	Display  string   `json:"display"`
}

// Item is one aggregated automatic ingredient entry across the selected meals.
type Item struct {
	IngredientID   string       `json:"ingredient_id"`
	Name           string       `json:"name"`
	ShopCategory   string       `json:"shop_category"`
	Amounts        []AmountPart `json:"amounts"`
	DisplayAmount  string       `json:"display_amount"`
	SourceDishes   []string     `json:"source_dishes"`
	SourceMealIDs  []string     `json:"source_meal_ids"`
	CheckedMealIDs []string     `json:"checked_meal_ids"`
	CheckState     string       `json:"check_state"`
	Checked        bool         `json:"checked"`
	IsPantry       bool         `json:"is_pantry"`
}

// CategoryGroup groups shopping items by supermarket aisle category.
type CategoryGroup struct {
	Category string `json:"category"`
	Items    []Item `json:"items"`
}

// Extra is a manual "顺便带" item attached to a specific meal.
type Extra struct {
	ID          string     `json:"id"`
	MealID      string     `json:"meal_id"`
	Label       string     `json:"label"`
	AddedBy     string     `json:"added_by"`
	AddedByName string     `json:"added_by_name"`
	Checked     bool       `json:"checked"`
	CheckedBy   *string    `json:"checked_by,omitempty"`
	CheckedAt   *time.Time `json:"checked_at,omitempty"`
}

// List is the full calculated shopping list payload for one or more meals.
type List struct {
	HouseholdID   string          `json:"household_id"`
	HouseholdName string          `json:"household_name"`
	Meals         []MealSummary   `json:"meals"`
	Diners        int             `json:"diners"`
	UniformDiners bool            `json:"uniform_diners"`
	Groups        []CategoryGroup `json:"groups"`
	PantryItems   []Item          `json:"pantry_items"`
	PantryNames   []string        `json:"pantry_names"`
	Extras        []Extra         `json:"extras"`
	Total         int             `json:"total"`
	Done          int             `json:"done"`
	Left          int             `json:"left"`
}

// ShareCreated is returned when creating a shareable shopping list card.
type ShareCreated struct {
	Token       string   `json:"token"`
	HouseholdID string   `json:"household_id"`
	MealIDs     []string `json:"meal_ids"`
}

// ShareView is returned when a household member opens a shared shopping list card.
type ShareView struct {
	Token             string `json:"token"`
	Valid             bool   `json:"valid"`
	InvalidReason     string `json:"invalid_reason,omitempty"`
	ResolvedFromDraft bool   `json:"resolved_from_draft"`
	HouseholdID       string `json:"household_id"`
	HouseholdName     string `json:"household_name"`
	List              *List  `json:"list,omitempty"`
}

// DemandLine is one raw recipe ingredient requirement for a specific meal before aggregation.
type DemandLine struct {
	MealID       string
	Diners       int
	DishName     string
	BaseServings int
	IngredientID string
	Name         string
	ShopCategory string
	SkipShopping bool
	Quantity     *float64
	QuantityText string
	Unit         string
}

// BuildList aggregates raw per-meal ingredient demands, pantry set, check states, and extras into a List.
func BuildList(
	householdID, householdName string,
	meals []MealSummary,
	demands []DemandLine,
	pantryIDs map[string]bool,
	pantryNames []string,
	checked map[string]map[string]bool, // ingredientID -> mealID -> true
	extras []Extra,
) List {
	type unitBucket struct {
		unit       string
		hasNumeric bool
		sum        float64
		texts      []string
		textSeen   map[string]bool
	}
	type ingBucket struct {
		id            string
		name          string
		category      string
		unitOrder     []string
		units         map[string]*unitBucket
		dishes        []string
		dishSeen      map[string]bool
		sourceMealIDs []string
		mealSeen      map[string]bool
	}

	buckets := make(map[string]*ingBucket)
	order := make([]string, 0)

	for _, d := range demands {
		if d.SkipShopping {
			continue
		}
		b, ok := buckets[d.IngredientID]
		if !ok {
			cat := d.ShopCategory
			if cat == "" {
				cat = "其他"
			}
			b = &ingBucket{
				id:       d.IngredientID,
				name:     d.Name,
				category: cat,
				units:    make(map[string]*unitBucket),
				dishSeen: make(map[string]bool),
				mealSeen: make(map[string]bool),
			}
			buckets[d.IngredientID] = b
			order = append(order, d.IngredientID)
		}
		if d.DishName != "" && !b.dishSeen[d.DishName] {
			b.dishSeen[d.DishName] = true
			b.dishes = append(b.dishes, d.DishName)
		}
		if d.MealID != "" && !b.mealSeen[d.MealID] {
			b.mealSeen[d.MealID] = true
			b.sourceMealIDs = append(b.sourceMealIDs, d.MealID)
		}

		ub, uok := b.units[d.Unit]
		if !uok {
			ub = &unitBucket{
				unit:     d.Unit,
				textSeen: make(map[string]bool),
			}
			b.units[d.Unit] = ub
			b.unitOrder = append(b.unitOrder, d.Unit)
		}
		if d.Quantity != nil {
			base := d.BaseServings
			if base <= 0 {
				base = 1
			}
			diners := d.Diners
			if diners <= 0 {
				diners = base
			}
			ub.hasNumeric = true
			ub.sum += (*d.Quantity) * float64(diners) / float64(base)
		} else if t := strings.TrimSpace(d.QuantityText); t != "" && !ub.textSeen[t] {
			ub.textSeen[t] = true
			ub.texts = append(ub.texts, t)
		}
	}

	byCat := make(map[string][]Item)
	pantryItems := make([]Item, 0)

	for _, ingID := range order {
		b := buckets[ingID]
		isCondiment := b.category == "调料"
		parts := make([]AmountPart, 0, len(b.unitOrder))
		displays := make([]string, 0, len(b.unitOrder))
		for _, u := range b.unitOrder {
			ub := b.units[u]
			part := AmountPart{Unit: ub.unit}
			var segs []string
			if ub.hasNumeric {
				val := ub.sum
				part.Quantity = &val
				segs = append(segs, RoundShopAmount(val, ub.unit, isCondiment))
			}
			if len(ub.texts) > 0 {
				part.Texts = ub.texts
				segs = append(segs, strings.Join(ub.texts, "/"))
			}
			part.Display = strings.Join(segs, " + ")
			parts = append(parts, part)
			if part.Display != "" {
				displays = append(displays, part.Display)
			}
		}

		checkedMeals := make([]string, 0, len(b.sourceMealIDs))
		if cm, ok := checked[b.id]; ok {
			for _, mid := range b.sourceMealIDs {
				if cm[mid] {
					checkedMeals = append(checkedMeals, mid)
				}
			}
		}
		state := CheckNone
		if len(b.sourceMealIDs) > 0 && len(checkedMeals) == len(b.sourceMealIDs) {
			state = CheckAll
		} else if len(checkedMeals) > 0 {
			state = CheckPartial
		}

		item := Item{
			IngredientID:   b.id,
			Name:           b.name,
			ShopCategory:   b.category,
			Amounts:        parts,
			DisplayAmount:  strings.Join(displays, " + "),
			SourceDishes:   b.dishes,
			SourceMealIDs:  b.sourceMealIDs,
			CheckedMealIDs: checkedMeals,
			CheckState:     state,
			Checked:        state == CheckAll,
			IsPantry:       pantryIDs[b.id],
		}
		if item.IsPantry {
			pantryItems = append(pantryItems, item)
		} else {
			byCat[b.category] = append(byCat[b.category], item)
		}
	}

	groups := make([]CategoryGroup, 0, len(categoryOrder))
	total := 0
	done := 0
	for _, cat := range categoryOrder {
		items := byCat[cat]
		if len(items) == 0 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool {
			return items[i].Name < items[j].Name
		})
		for _, it := range items {
			total++
			if it.CheckState == CheckAll {
				done++
			}
		}
		groups = append(groups, CategoryGroup{Category: cat, Items: items})
	}
	sort.SliceStable(pantryItems, func(i, j int) bool {
		return pantryItems[i].Name < pantryItems[j].Name
	})

	if extras == nil {
		extras = []Extra{}
	}
	for _, ex := range extras {
		total++
		if ex.Checked {
			done++
		}
	}

	diners := 4
	uniform := true
	if len(meals) > 0 {
		diners = meals[0].Diners
		for _, m := range meals[1:] {
			if m.Diners != diners {
				uniform = false
				break
			}
		}
	}
	if meals == nil {
		meals = []MealSummary{}
	}
	if pantryNames == nil {
		pantryNames = []string{}
	}

	return List{
		HouseholdID:   householdID,
		HouseholdName: householdName,
		Meals:         meals,
		Diners:        diners,
		UniformDiners: uniform,
		Groups:        groups,
		PantryItems:   pantryItems,
		PantryNames:   pantryNames,
		Extras:        extras,
		Total:         total,
		Done:          done,
		Left:          total - done,
	}
}

// RoundShopAmount formats a summed raw ingredient quantity for grocery shopping display.
// Rounding happens only after summing raw quantities across dishes/meals within the same unit.
func RoundShopAmount(val float64, unit string, isCondiment bool) string {
	var body string
	switch unit {
	case "g", "克", "ml", "毫升":
		var n int64
		if val >= 100 {
			n = int64(math.Round(val/10) * 10)
		} else {
			n = int64(math.Max(5, math.Ceil(val/5)*5))
		}
		body = strconv.FormatInt(n, 10) + unit
	default:
		if countableUnits[unit] {
			n := int64(math.Max(1, math.Round(val)))
			body = strconv.FormatInt(n, 10) + " " + unit
		} else {
			num := formatHalfStep(val)
			if unit != "" {
				body = num + " " + unit
			} else {
				body = num
			}
		}
	}
	if isCondiment {
		return "用 " + body
	}
	return body
}

func formatHalfStep(val float64) string {
	if math.Abs(val-math.Round(val)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(val)), 10)
	}
	if val >= 10 {
		return strconv.FormatInt(int64(math.Round(val)), 10)
	}
	rounded := math.Round(val*2) / 2
	if rounded < 0.5 {
		rounded = 0.5
	}
	if math.Abs(rounded-math.Round(rounded)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(rounded)), 10)
	}
	whole := int64(math.Floor(rounded))
	if whole > 0 {
		return strconv.FormatInt(whole, 10) + "½"
	}
	return "½"
}

// DeduplicateIDs keeps the first occurrence of each non-empty trimmed ID in order.
func DeduplicateIDs(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		id := strings.TrimSpace(r)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
