package photos

import (
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/api"
)

type Handler struct {
	service   service
	validator api.Validator
}

func NewHandler(db *sqlx.DB, storage Storage, validator api.Validator) Handler {
	return Handler{service: service{db: db, storage: storage}, validator: validator}
}

func (h Handler) Register(private *gin.RouterGroup) {
	private.POST("/images", h.issue)
	private.PUT("/images/:id/completion", h.complete)
}

func (h Handler) issue(c *gin.Context) {
	var in struct {
		Mime string `json:"mime_type" binding:"required,oneof=image/jpeg image/png image/webp"`
		Size int64  `json:"size" binding:"gte=1,lte=8388608"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	grant, err := h.service.issue(c.Request.Context(), api.UserID(c), in.Mime, in.Size)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.Created(c, "可以上传", grant)
}

func (h Handler) complete(c *gin.Context) {
	id, ok := api.PathID(c, "id", "图片 ID 格式无效")
	if !ok {
		return
	}
	photo, err := h.service.complete(c.Request.Context(), api.UserID(c), id)
	if err != nil {
		api.FailError(c, err)
		return
	}
	api.OK(c, "上传成功", photo)
}
