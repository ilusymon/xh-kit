package community

import (
	"time"

	"xh_kit/backend/internal/recipe"
)

type reference struct {
	ID string `json:"id"`
}

type publishInput struct {
	RequestID  string   `json:"request_id" binding:"required"`
	Title      string   `json:"title" binding:"required,max=20"`
	Body       string   `json:"body" binding:"max=10000"`
	CoverKey   string   `json:"cover_key" binding:"required,max=512"`
	CoverRatio float64  `json:"cover_ratio" binding:"gte=0.001,lte=999.999"`
	Channels   []string `json:"channels" binding:"required,min=1,max=5,unique,dive,oneof=家常菜 快手菜 下饭 主食 汤羹"`
	RecipeID   string   `json:"recipe_id"`
	MealID     string   `json:"meal_id"`
	Latitude   *float64 `json:"latitude" binding:"omitempty,gte=-90,lte=90"`
	Longitude  *float64 `json:"longitude" binding:"omitempty,gte=-180,lte=180"`
}

type note struct {
	LocalRecipeID *string       `db:"-" json:"local_recipe_id,omitempty"`
	ID            string        `json:"id"`
	AuthorID      string        `db:"author_id" json:"author_id"`
	Author        string        `json:"author"`
	Title         string        `json:"title"`
	Body          string        `json:"body"`
	CoverKey      string        `db:"cover_key" json:"-"`
	CoverURL      string        `db:"cover_url" json:"cover_url"`
	CoverRatio    float64       `db:"cover_ratio" json:"cover_ratio"`
	PublishedAt   time.Time     `db:"published_at" json:"published_at"`
	ChannelNames  string        `db:"channel_names" json:"-"`
	Channels      []string      `db:"-" json:"channels"`
	Distance      *float64      `db:"distance_m" json:"distance_m,omitempty"`
	Likes         int           `json:"likes"`
	Favorites     int           `json:"favorites"`
	Comments      int           `json:"comments"`
	Liked         bool          `json:"liked"`
	Favorited     bool          `json:"favorited"`
	Following     bool          `json:"following"`
	RecipeID      *string       `db:"recipe_id" json:"recipe_id,omitempty"`
	HouseholdID   string        `db:"household_id" json:"-"`
	Recipe        *publicRecipe `db:"-" json:"recipe,omitempty"`
}

type publicRecipe struct {
	CookingNote  string              `json:"cooking_note"`
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Category     string              `json:"category"`
	Difficulty   string              `json:"difficulty"`
	BaseServings int                 `json:"base_servings"`
	CoverURL     string              `json:"cover_url"`
	Ingredients  []recipe.Ingredient `json:"ingredients"`
	Steps        []recipe.Step       `json:"steps"`
}

type comment struct {
	ID        string    `json:"id"`
	AuthorID  string    `db:"author_id" json:"author_id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type feedFilter struct {
	Feed, Channel, Query, User string
	Latitude, Longitude        float64
}

type summary struct {
	Following int `json:"following"`
	Notes     int `json:"notes"`
	Likes     int `json:"likes"`
	Favorites int `json:"favorites"`
}
