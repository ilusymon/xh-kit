package recipe

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/api"
)

type Handler struct {
	service   service
	validator api.Validator
}

func NewHandler(db *sqlx.DB, reader URLReader, validator api.Validator) Handler {
	return Handler{service: service{db: db, reader: reader}, validator: validator}
}

func (h Handler) Register(private *gin.RouterGroup) {
	homes := private.Group("/households/:household_id")
	homes.POST("/recipes", h.create)
	homes.GET("/recipes", h.list)
	homes.GET("/favorite-recipes", h.listFavorites)
	homes.GET("/recipes/:recipe_id", h.get)
	homes.PUT("/recipes/:recipe_id", h.update)
	homes.DELETE("/recipes/:recipe_id", h.archive)
	homes.PUT("/recipes/:recipe_id/favorite", h.setFavorite)
	homes.DELETE("/recipes/:recipe_id/favorite", h.clearFavorite)
}

func (h Handler) create(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		RequestID string `json:"request_id" binding:"required"`
		writeRequest
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	outcome, err := h.service.create(c.Request.Context(), householdID, api.UserID(c), in.RequestID, in.writeRequest)
	if err != nil {
		api.FailError(c, err)
		return
	}
	if outcome.status == http.StatusCreated {
		api.Created(c, outcome.message, outcome.data)
		return
	}
	api.OK(c, outcome.message, outcome.data)
}

func (h Handler) list(c *gin.Context) {
	h.listWithFilter(c, c.Query("favorited") == "true")
}

func (h Handler) listFavorites(c *gin.Context) {
	h.listWithFilter(c, true)
}

func (h Handler) listWithFilter(c *gin.Context, favorited bool) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	if rawFav, exists := c.GetQuery("favorited"); exists && rawFav != "true" && rawFav != "false" {
		api.Fail(c, api.ValidationError, api.ErrorDetail{Field: "favorited", Issue: "取值须为 true 或 false"})
		return
	}
	category := strings.TrimSpace(c.Query("category"))
	q := strings.TrimSpace(c.Query("q"))
	scope := "recipes:" + householdID + ":" + category + ":" + q + ":" + strconv.FormatBool(favorited)
	limit, after, ok := api.PageBounds(c, scope)
	if !ok {
		return
	}
	rows, err := h.service.list(c.Request.Context(), householdID, api.UserID(c), listFilter{
		Category:  category,
		Query:     q,
		Favorited: favorited,
		AfterID:   after,
		Limit:     limit + 1,
	})
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", api.CursorPage(rows, limit, scope, func(r Recipe) string { return r.ID }))
}

func (h Handler) get(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	var servings int
	if raw, exists := c.GetQuery("servings"); exists {
		val, err := strconv.Atoi(raw)
		if err != nil || val < 1 || val > 12 {
			api.Fail(c, api.ValidationError, api.ErrorDetail{Field: "servings", Issue: "换算人份须为 1–12"})
			return
		}
		servings = val
	}
	result, err := h.service.get(c.Request.Context(), householdID, api.UserID(c), recipeID, servings)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) update(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Revision *int64 `json:"revision" binding:"required"`
		writeRequest
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.update(c.Request.Context(), householdID, api.UserID(c), recipeID, *in.Revision, in.writeRequest)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已保存", result)
}

func (h Handler) archive(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.archive(c.Request.Context(), householdID, api.UserID(c), recipeID); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已归档", nil)
}

func (h Handler) setFavorite(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Favorited *bool `json:"favorited" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	if err := h.service.setFavorite(c.Request.Context(), householdID, api.UserID(c), recipeID, *in.Favorited); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", gin.H{"recipe_id": recipeID, "favorited": *in.Favorited})
}

func (h Handler) clearFavorite(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.setFavorite(c.Request.Context(), householdID, api.UserID(c), recipeID, false); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", gin.H{"recipe_id": recipeID, "favorited": false})
}
