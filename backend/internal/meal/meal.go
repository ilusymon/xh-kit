package meal

import (
	"time"

	"xh_kit/backend/internal/recipe"
)

const (
	StatusDraft     = "draft"
	StatusPending   = "pending"
	StatusCompleted = "completed"
)

const (
	TypeBreakfast = "breakfast"
	TypeLunch     = "lunch"
	TypeDinner    = "dinner"
	TypeSnack     = "snack"
)

var shanghaiZone = time.FixedZone("Asia/Shanghai", 8*60*60)

// Dish represents one ordered dish entry inside a draft or scheduled meal.
type Dish struct {
	RecipeID    string         `json:"recipe_id"`
	AddedBy     string         `json:"added_by"`
	AddedByName string         `json:"added_by_name"`
	Position    int            `json:"position"`
	Recipe      *recipe.Recipe `json:"recipe,omitempty"`
}

// Meal represents a household shared draft, pending arrangement, or completed meal.
type Meal struct {
	ID           string     `json:"id"`
	HouseholdID  string     `json:"household_id"`
	ServiceDate  *string    `json:"service_date"`
	MealType     *string    `json:"meal_type"`
	TargetAt     *time.Time `json:"target_at,omitempty"`
	Status       string     `json:"status"`
	Diners       int        `json:"diners"`
	Revision     int64      `json:"revision"`
	DishCount    int        `json:"dish_count"`
	TotalMinutes int        `json:"total_minutes"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	Dishes       []Dish     `json:"dishes"`
}

// CompletionResult matches the R01 meal completion contract while embedding the frozen meal snapshot.
type CompletionResult struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Revision    int64     `json:"revision"`
	CompletedAt time.Time `json:"completed_at"`
	Meal        Meal      `json:"meal"`
}

// TopRecipe represents a ranked frequently cooked dish in household stats.
type TopRecipe struct {
	RecipeID        string     `json:"recipe_id"`
	Name            string     `json:"name"`
	Category        string     `json:"category"`
	CoverKey        *string    `json:"cover_key"`
	CoverURL        string     `json:"cover_url,omitempty"`
	SpecialtyUserID *string    `json:"specialty_user_id"`
	SpecialtyName   string     `json:"specialty_name"`
	TimesCooked     int        `json:"times_cooked"`
	LastCookedAt    *time.Time `json:"last_cooked_at"`
}

// MemberStat tracks per-member specialty and cooking counts keyed by user_id.
type MemberStat struct {
	UserID         string `json:"user_id"`
	DisplayName    string `json:"display_name"`
	CookingBio     string `json:"cooking_bio"`
	IsOwner        bool   `json:"is_owner"`
	SpecialtyCount int    `json:"specialty_count"`
	MadeCount      int    `json:"made_count"`
}

// Stats aggregates household cooking numbers, top dishes, and member rankings.
type Stats struct {
	HouseholdID   string       `json:"household_id"`
	HouseholdName string       `json:"household_name"`
	RecipeCount   int          `json:"recipe_count"`
	CookCount     int          `json:"cook_count"`
	TopRecipes    []TopRecipe  `json:"top_recipes"`
	Members       []MemberStat `json:"members"`
}

// RecordShare is the shareable post-meal record payload anchored to a completed meal snapshot.
type RecordShare struct {
	Token         string `json:"token"`
	HouseholdID   string `json:"household_id"`
	HouseholdName string `json:"household_name"`
	MealID        string `json:"meal_id"`
	CookCount     int    `json:"cook_count"`
	Meal          Meal   `json:"meal"`
}

func validMealType(v string) bool {
	return v == TypeBreakfast || v == TypeLunch || v == TypeDinner || v == TypeSnack
}

func validListStatus(v string) bool {
	return v == StatusPending || v == StatusCompleted
}
