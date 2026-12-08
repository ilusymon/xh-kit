package shopping

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/api"
)

type Handler struct {
	service   service
	validator api.Validator
}

func NewHandler(db *sqlx.DB, validator api.Validator) Handler {
	return Handler{service: service{db: db}, validator: validator}
}

func (h Handler) Register(private *gin.RouterGroup) {
	homes := private.Group("/households/:household_id")
	homes.GET("/shopping", h.getList)
	homes.PUT("/shopping/checks", h.setCheck)
	homes.PUT("/draft/diners", h.setDraftDiners)
	homes.PUT("/meals/diners", h.setMealsDiners)
	homes.PUT("/meals/:meal_id/diners", h.setSingleMealDiners)
	homes.GET("/pantry", h.getPantry)
	homes.PUT("/pantry", h.addPantry)
	homes.POST("/pantry", h.addPantry)
	homes.DELETE("/pantry", h.removePantry)
	homes.POST("/meals/:meal_id/extras", h.addExtra)
	homes.PUT("/meals/:meal_id/extras/:extra_id/check", h.checkExtra)
	homes.DELETE("/meals/:meal_id/extras/:extra_id", h.deleteExtra)
	homes.POST("/shopping-shares", h.createShare)
	private.GET("/shopping-shares/:token", h.getShare)
}

func (h Handler) getList(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var rawIDs []string
	if q := strings.TrimSpace(c.Query("meal_ids")); q != "" {
		rawIDs = strings.Split(q, ",")
	}
	result, err := h.service.getList(c.Request.Context(), householdID, api.UserID(c), rawIDs)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) setDraftDiners(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Diners *int `json:"diners" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.setDraftDiners(c.Request.Context(), householdID, api.UserID(c), *in.Diners)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) setSingleMealDiners(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Diners *int `json:"diners" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.setMealsDiners(c.Request.Context(), householdID, api.UserID(c), []string{mealID}, *in.Diners)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) setMealsDiners(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		MealIDs []string `json:"meal_ids" binding:"required"`
		Diners  *int     `json:"diners" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.setMealsDiners(c.Request.Context(), householdID, api.UserID(c), in.MealIDs, *in.Diners)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) getPantry(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	items, err := h.service.getPantry(c.Request.Context(), householdID, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", gin.H{"items": items})
}

func (h Handler) addPantry(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	items, err := h.service.addPantry(c.Request.Context(), householdID, api.UserID(c), in.Name)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", gin.H{"items": items})
}

func (h Handler) removePantry(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	name := strings.TrimSpace(c.Query("name"))
	if name == "" && c.Request.ContentLength != 0 {
		var in struct {
			Name string `json:"name"`
		}
		if !api.BindJSON(c, &in, h.validator) {
			return
		}
		name = strings.TrimSpace(in.Name)
	}
	items, err := h.service.removePantry(c.Request.Context(), householdID, api.UserID(c), name)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", gin.H{"items": items})
}

func (h Handler) setCheck(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		MealIDs      []string `json:"meal_ids" binding:"required"`
		IngredientID string   `json:"ingredient_id" binding:"required"`
		Checked      *bool    `json:"checked" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.setCheck(c.Request.Context(), householdID, api.UserID(c), in.MealIDs, in.IngredientID, *in.Checked)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) addExtra(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Label string `json:"label" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.addExtra(c.Request.Context(), householdID, api.UserID(c), mealID, in.Label)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "已添加", result)
}

func (h Handler) checkExtra(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	extraID, ok := api.PathID(c, "extra_id", "物品 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Checked *bool `json:"checked" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.checkExtra(c.Request.Context(), householdID, api.UserID(c), mealID, extraID, *in.Checked)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) deleteExtra(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	extraID, ok := api.PathID(c, "extra_id", "物品 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.deleteExtra(c.Request.Context(), householdID, api.UserID(c), mealID, extraID); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已删除", gin.H{"id": extraID})
}

func (h Handler) createShare(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var mealIDs []string
	if c.Request.ContentLength != 0 {
		var in struct {
			MealIDs []string `json:"meal_ids"`
		}
		if !api.BindJSON(c, &in, h.validator) {
			return
		}
		mealIDs = in.MealIDs
	}
	result, err := h.service.createShare(c.Request.Context(), householdID, api.UserID(c), mealIDs)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "已生成", result)
}

func (h Handler) getShare(c *gin.Context) {
	rawToken := strings.TrimSpace(c.Param("token"))
	result, err := h.service.getShare(c.Request.Context(), api.UserID(c), rawToken)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}
