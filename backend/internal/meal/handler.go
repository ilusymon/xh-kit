package meal

import (
	"encoding/json"
	"net/http"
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
	homes.GET("/draft", h.getDraft)
	homes.GET("/drafts/current", h.getDraft)
	homes.GET("/drafts/:draft_id", h.getDraftByID)
	homes.PATCH("/draft", h.patchDraft)
	homes.PUT("/draft/dishes/:recipe_id", h.putDraftDish)
	homes.DELETE("/draft/dishes/:recipe_id", h.deleteDraftDish)
	homes.DELETE("/draft/dishes", h.clearDraft)
	homes.POST("/draft/random", h.randomizeDraft)
	homes.POST("/meals", h.confirm)
	homes.GET("/meals", h.listMeals)
	homes.GET("/meals/:meal_id", h.getMeal)
	homes.PUT("/meals/:meal_id/dishes", h.updateMealDishes)
	homes.PUT("/meals/:meal_id/completion", h.completeMeal)
	homes.POST("/meals/:meal_id/shares", h.createRecordShare)
	homes.GET("/stats", h.stats)
	private.GET("/meal-shares/:token", h.getRecordShare)
}

func (h Handler) getDraft(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.getDraft(c.Request.Context(), householdID, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) getDraftByID(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	draftID, ok := api.PathID(c, "draft_id", "草稿 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.getDraftByID(c.Request.Context(), householdID, api.UserID(c), draftID)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) patchDraft(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if !api.BindJSON(c, &raw, h.validator) {
		return
	}
	var mealType *string
	if v, exists := raw["meal_type"]; exists {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			api.Fail(c, api.ValidationError, api.ErrorDetail{Field: "meal_type", Issue: "字段类型或格式不正确"})
			return
		}
		trimmed := strings.TrimSpace(s)
		mealType = &trimmed
	}
	var hasDate bool
	var serviceDate *string
	if v, exists := raw["service_date"]; exists {
		hasDate = true
		if string(v) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				api.Fail(c, api.ValidationError, api.ErrorDetail{Field: "service_date", Issue: "字段类型或格式不正确"})
				return
			}
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				serviceDate = &trimmed
			}
		}
	}
	result, err := h.service.patchDraft(c.Request.Context(), householdID, api.UserID(c), mealType, hasDate, serviceDate)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) putDraftDish(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	selected := true
	if c.Request.ContentLength != 0 {
		var in struct {
			Selected *bool `json:"selected"`
		}
		if !api.BindJSON(c, &in, h.validator) {
			return
		}
		if in.Selected != nil {
			selected = *in.Selected
		}
	}
	result, err := h.service.setDraftDish(c.Request.Context(), householdID, api.UserID(c), recipeID, selected)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) deleteDraftDish(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	recipeID, ok := api.PathID(c, "recipe_id", "菜谱 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.setDraftDish(c.Request.Context(), householdID, api.UserID(c), recipeID, false)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) clearDraft(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.clearDraft(c.Request.Context(), householdID, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已清空", result)
}

func (h Handler) randomizeDraft(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.randomizeDraft(c.Request.Context(), householdID, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) confirm(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		RequestID   string  `json:"request_id" binding:"required"`
		DraftID     string  `json:"draft_id" binding:"required"`
		Revision    *int64  `json:"revision" binding:"required"`
		ServiceDate string  `json:"service_date" binding:"required"`
		MealType    string  `json:"meal_type" binding:"required"`
		TargetAt    *string `json:"target_at"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	outcome, err := h.service.confirm(c.Request.Context(), householdID, api.UserID(c), confirmInput{
		RequestID:   in.RequestID,
		DraftID:     in.DraftID,
		Revision:    *in.Revision,
		ServiceDate: in.ServiceDate,
		MealType:    in.MealType,
		TargetAt:    in.TargetAt,
	})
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

func (h Handler) listMeals(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	serviceDate := strings.TrimSpace(c.Query("service_date"))
	fromDate := strings.TrimSpace(c.Query("from_date"))
	toDate := strings.TrimSpace(c.Query("to_date"))
	scope := "meals:" + householdID + ":" + status + ":" + serviceDate + ":" + fromDate + ":" + toDate
	limit, after, ok := api.PageBounds(c, scope)
	if !ok {
		return
	}
	rows, err := h.service.listMeals(c.Request.Context(), householdID, api.UserID(c), mealFilter{
		Status:      status,
		ServiceDate: serviceDate,
		FromDate:    fromDate,
		ToDate:      toDate,
		AfterID:     after,
		Limit:       limit + 1,
	})
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", api.CursorPage(rows, limit, scope, func(m Meal) string { return m.ID }))
}

func (h Handler) getMeal(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.getMeal(c.Request.Context(), householdID, api.UserID(c), mealID)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) updateMealDishes(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		Revision  *int64   `json:"revision" binding:"required"`
		RecipeIDs []string `json:"recipe_ids" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.updateMealDishes(c.Request.Context(), householdID, api.UserID(c), mealID, *in.Revision, in.RecipeIDs)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已更新", result)
}

func (h Handler) completeMeal(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	var in struct {
		RequestID string `json:"request_id" binding:"required"`
		Revision  *int64 `json:"revision" binding:"required"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.completeMeal(c.Request.Context(), householdID, api.UserID(c), mealID, in.RequestID, *in.Revision)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已完成", result)
}

func (h Handler) stats(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.stats(c.Request.Context(), householdID, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) createRecordShare(c *gin.Context) {
	householdID, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	mealID, ok := api.PathID(c, "meal_id", "餐次 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.createRecordShare(c.Request.Context(), householdID, api.UserID(c), mealID)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "已生成", result)
}

func (h Handler) getRecordShare(c *gin.Context) {
	rawToken := strings.TrimSpace(c.Param("token"))
	result, err := h.service.getRecordShare(c.Request.Context(), api.UserID(c), rawToken)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}
