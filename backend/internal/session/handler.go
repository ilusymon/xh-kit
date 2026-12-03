package session

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/sirupsen/logrus"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
)

type Handler struct {
	service   service
	validator api.Validator
	logger    *logrus.Logger
}

func NewHandler(db *sqlx.DB, appID, secret string, client HTTPClient, validator api.Validator, logger *logrus.Logger) Handler {
	return Handler{service: service{db: db, appID: appID, secret: secret, client: client}, validator: validator, logger: logger}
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
		var wechat *apperr.WeChatLoginError
		if errors.As(err, &wechat) && h.logger != nil {
			h.logger.WithFields(logrus.Fields{
				"trace_id": api.TraceID(c.Request.Context()), "wechat_app_id": h.service.appID,
				"wechat_errcode": wechat.Code,
			}).Warn("WeChat login rejected")
		}
		api.FailError(c, err)
		return
	}
	api.Created(c, "登录成功", result)
}
