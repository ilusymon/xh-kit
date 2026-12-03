package session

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

func NewHandler(db *sqlx.DB, appID, secret string, client HTTPClient, validator api.Validator) Handler {
	return Handler{service: service{db: db, appID: appID, secret: secret, client: client}, validator: validator}
}

func (h Handler) Register(public, private *gin.RouterGroup) {
	public.POST("/sessions", h.create)
	private.GET("/sessions/current", current)
	private.GET("/session", current) // v1 compatibility
}

func current(c *gin.Context) {
	api.OK(c, "成功", gin.H{"user_id": api.UserID(c)})
}

func (h Handler) Authenticate(c *gin.Context) {
	scheme, value, ok := strings.Cut(c.GetHeader("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(value) != 43 {
		api.Fail(c, api.Unauthenticated)
		return
	}
	user, err := h.service.authenticate(c.Request.Context(), value)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.SetUserID(c, user)
}

func (h Handler) create(c *gin.Context) {
	var in struct {
		Code string `json:"code" binding:"required,max=256"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	result, err := h.service.login(c.Request.Context(), in.Code)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "登录成功", result)
}
