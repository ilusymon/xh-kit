package recipe

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// Ingredient represents one ordered ingredient line on a recipe.
type Ingredient struct {
	Name          string   `json:"name"`
	Quantity      *float64 `json:"quantity,omitempty"`
	QuantityText  string   `json:"quantity_text,omitempty"`
	Amount        string   `json:"amount"`
	DisplayAmount string   `json:"display_amount,omitempty"`
	Unit          string   `json:"unit"`
}

// Step represents one ordered cooking step on a recipe.
type Step struct {
	StepNo      int    `json:"step_no"`
	Instruction string `json:"instruction"`
	Heat        string `json:"heat"`
	Minutes     int    `json:"minutes"`
	Tip         string `json:"tip"`
}

// Recipe is the full household recipe representation returned by detail and list queries.
type Recipe struct {
	ID              string       `json:"id"`
	HouseholdID     string       `json:"household_id"`
	Name            string       `json:"name"`
	Category        string       `json:"category"`
	Difficulty      string       `json:"difficulty"`
	BaseServings    int          `json:"base_servings"`
	Servings        int          `json:"servings,omitempty"`
	CoverKey        *string      `json:"cover_key"`
	CoverURL        string       `json:"cover_url,omitempty"`
	CookingNote     string       `json:"cooking_note"`
	CreatedBy       string       `json:"created_by"`
	SpecialtyUserID *string      `json:"specialty_user_id"`
	SpecialtyName   string       `json:"specialty_name"`
	SourceNoteID    *string      `json:"source_note_id,omitempty"`
	Revision        int64        `json:"revision"`
	TotalMinutes    int          `json:"total_minutes"`
	TimesCooked     int          `json:"times_cooked"`
	LastCookedAt    *time.Time   `json:"last_cooked_at"`
	Favorited       bool         `json:"favorited"`
	Archived        bool         `json:"-"`
	Ingredients     []Ingredient `json:"ingredients"`
	Steps           []Step       `json:"steps"`
}

// CreatedRecipe matches the R01 201 Created payload for recipe creation.
type CreatedRecipe struct {
	ID          string `json:"id"`
	HouseholdID string `json:"household_id"`
	Revision    int64  `json:"revision"`
}

type ingredientInput struct {
	Name         string          `json:"name"`
	Quantity     json.RawMessage `json:"quantity"`
	QuantityText string          `json:"quantity_text"`
	Unit         string          `json:"unit"`
}

type stepInput struct {
	Instruction string `json:"instruction"`
	Heat        string `json:"heat"`
	Minutes     int    `json:"minutes"`
	Tip         string `json:"tip"`
}

type writeInput struct {
	Name            string
	SpecialtyUserID string
	Category        string
	Difficulty      string
	BaseServings    int
	CoverKey        *string
	CookingNote     string
	Ingredients     []normalizedIngredient
	Steps           []stepInput
}

type normalizedIngredient struct {
	Name         string   `json:"name"`
	Quantity     *float64 `json:"quantity,omitempty"`
	QuantityText *string  `json:"quantity_text,omitempty"`
	Unit         string   `json:"unit"`
}

func formatQuantity(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// ScaleAmount scales numeric quantities using the prototype half-step / integer rounding rule,
// while preserving textual quantities like "适量" or "少许" verbatim.
func ScaleAmount(quantity *float64, text string, base, servings int) string {
	if quantity == nil {
		return text
	}
	if base <= 0 {
		base = 1
	}
	val := (*quantity) * float64(servings) / float64(base)
	if math.Abs(val-math.Round(val)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(val)), 10)
	}
	if val >= 10 {
		return strconv.FormatInt(int64(math.Round(val)), 10)
	}
	rounded := math.Round(val*2) / 2
	if math.Abs(rounded-math.Round(rounded)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(rounded)), 10)
	}
	whole := int64(math.Floor(rounded))
	if whole > 0 {
		return strconv.FormatInt(whole, 10) + "½"
	}
	return "½"
}

var fixedShopCategories = map[string]string{
	"虾皮": "主食干货", "枸杞": "主食干货", "八角": "主食干货", "干辣椒": "主食干货",
	"白芝麻": "主食干货", "海带": "主食干货", "紫菜": "主食干货", "细面": "主食干货",
	"面粉": "主食干货", "馄饨皮": "主食干货", "隔夜米饭": "主食干货", "米饭": "主食干货",
	"猪油": "调料", "郫县豆瓣": "调料", "蒸鱼豉油": "调料", "花椒粉": "调料",
	"可乐": "其他", "葱花": "蔬菜豆制品",
}

// ClassifyIngredient maps an ingredient name to its default shopping aisle category.
func ClassifyIngredient(name string) string {
	return classifyIngredient(name)
}

func classifyIngredient(name string) string {
	if cat, ok := fixedShopCategories[name]; ok {
		return cat
	}
	for _, kw := range []string{"油", "酱", "醋", "盐", "糖", "抽", "酒", "粉", "豉"} {
		if strings.Contains(name, kw) {
			return "调料"
		}
	}
	for _, kw := range []string{"肉", "排", "翅", "鱼", "鸡", "鸭", "蛋", "虾仁", "牛", "羊"} {
		if strings.Contains(name, kw) {
			return "肉禽蛋"
		}
	}
	for _, kw := range []string{"葱", "姜", "蒜", "菜", "瓜", "椒", "茄", "豆腐", "番茄", "土豆", "萝卜", "菇", "花", "笋", "芹", "香菜"} {
		if strings.Contains(name, kw) {
			return "蔬菜豆制品"
		}
	}
	return "其他"
}
