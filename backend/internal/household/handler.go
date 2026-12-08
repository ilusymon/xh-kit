package household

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
	private.GET("/personal/kitchen", h.personalKitchen)
	homes := private.Group("/households")
	homes.GET("/current", h.current)
	homes.GET("", h.list)
	homes.POST("", h.create)
	homes.GET("/:household_id", h.get)
	homes.DELETE("/:household_id", h.dissolve)
	homes.GET("/:household_id/members", h.members)
	homes.DELETE("/:household_id/members/current", h.leave)
	homes.GET("/:household_id/members/:user_id", h.member)
	homes.PUT("/:household_id/selection", h.selectHousehold)
	homes.POST("/:household_id/invites", h.createInvite)
	private.GET("/invites/:token", h.preview)
	private.POST("/invites/:token/memberships", h.join)
	// Existing v1 clients can continue to submit invitation tokens in the body.
	private.POST("/invites/preview", h.legacyPreview)
	private.POST("/invites/join", h.legacyJoin)
}

func (h Handler) current(c *gin.Context) {
	result, err := h.service.current(c.Request.Context(), api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) personalKitchen(c *gin.Context) {
	result, err := h.service.personalKitchen(c.Request.Context(), api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) list(c *gin.Context) {
	scope := "homes:" + api.UserID(c)
	limit, after, ok := api.PageBounds(c, scope)
	if !ok {
		return
	}
	rows, err := h.service.list(c.Request.Context(), api.UserID(c), after, limit+1)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", api.CursorPage(rows, limit, scope, func(h Summary) string { return h.ID }))
}

func (h Handler) create(c *gin.Context) {
	var in struct {
		Name    string `json:"name" binding:"required,max=128"`
		Display string `json:"display_name" binding:"required,max=128"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.create(c.Request.Context(), api.UserID(c), in.Name, in.Display)
	if err != nil {
		api.FailError(c, err)
		return
	}
	if result.created {
		api.Created(c, "已创建", result.household)
		return
	}
	api.OK(c, "已有家庭", result.household)
}

func (h Handler) get(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.get(c.Request.Context(), id, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) member(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	target, ok := api.PathID(c, "user_id", "成员 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.member(c.Request.Context(), id, api.UserID(c), target)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) members(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	scope := "members:" + id
	limit, after, ok := api.PageBounds(c, scope)
	if !ok {
		return
	}
	rows, err := h.service.members(c.Request.Context(), id, api.UserID(c), after, limit+1)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", api.CursorPage(rows, limit, scope, func(m Member) string { return m.UserID }))
}

func (h Handler) selectHousehold(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.selectHousehold(c.Request.Context(), id, api.UserID(c)); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", gin.H{"id": id})
}

func (h Handler) leave(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.leave(c.Request.Context(), id, api.UserID(c)); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已退出家庭", nil)
}

func (h Handler) dissolve(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	if err := h.service.dissolve(c.Request.Context(), id, api.UserID(c)); err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "已解散家庭", nil)
}

func (h Handler) createInvite(c *gin.Context) {
	id, ok := api.PathID(c, "household_id", "家庭 ID 格式无效")
	if !ok {
		return
	}
	result, err := h.service.invite(c.Request.Context(), id, api.UserID(c))
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "已创建", result)
}

func invitationToken(c *gin.Context) (string, bool) {
	value := c.Param("token")
	if len(value) != 43 || strings.Trim(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-") != "" {
		api.Fail(c, api.ValidationError, api.ErrorDetail{Field: "token", Issue: "邀请凭据格式无效"})
		return "", false
	}
	return value, true
}

func (h Handler) preview(c *gin.Context) {
	value, ok := invitationToken(c)
	if !ok {
		return
	}
	h.readInvitation(c, value)
}

func (h Handler) legacyPreview(c *gin.Context) {
	var in struct {
		Token string `json:"token" binding:"required,len=43"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	h.readInvitation(c, in.Token)
}

func (h Handler) readInvitation(c *gin.Context, value string) {
	result, err := h.service.preview(c.Request.Context(), value)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "成功", result)
}

func (h Handler) join(c *gin.Context) {
	value, ok := invitationToken(c)
	if !ok {
		return
	}
	var in struct {
		Display string `json:"display_name" binding:"required,max=128"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	h.joinFamily(c, value, in.Display)
}

func (h Handler) legacyJoin(c *gin.Context) {
	var in struct {
		Token   string `json:"token" binding:"required,len=43"`
		Display string `json:"display_name" binding:"required,max=128"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	h.joinFamily(c, in.Token, in.Display)
}

func (h Handler) joinFamily(c *gin.Context, value, display string) {
	result, err := h.service.join(c.Request.Context(), api.UserID(c), value, display)
	if err != nil {
		api.FailError(c, err)
		return
	}
	data := gin.H{"household_id": result.householdID}
	if result.alreadyActive {
		api.OK(c, "已在家庭中", data)
		return
	}
	api.Created(c, "已加入家庭", data)
}
