package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type response struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"trace_id"`
}

func OK(c *gin.Context, message string, data any) {
	c.JSON(http.StatusOK, response{"OK", message, data, TraceID(c.Request.Context())})
}

func Created(c *gin.Context, message string, data any) {
	c.JSON(http.StatusCreated, response{"OK", message, data, TraceID(c.Request.Context())})
}

// Page builds the data for a cursor-paginated response. A nil cursor ends the list.
func Page[T any](items []T, nextCursor *string) gin.H {
	if items == nil {
		items = []T{}
	}
	return gin.H{"items": items, "next_cursor": nextCursor}
}

type ErrorCode string

const (
	ValidationError     ErrorCode = "VALIDATION_ERROR"
	Unauthenticated     ErrorCode = "UNAUTHENTICATED"
	HouseholdForbidden  ErrorCode = "HOUSEHOLD_FORBIDDEN"
	ResourceNotFound    ErrorCode = "RESOURCE_NOT_FOUND"
	RevisionConflict    ErrorCode = "REVISION_CONFLICT"
	IdempotencyConflict ErrorCode = "IDEMPOTENCY_CONFLICT"
	EmptyDraft          ErrorCode = "EMPTY_DRAFT"
	RecipeNameTaken     ErrorCode = "RECIPE_NAME_TAKEN"
	InviteInvalid       ErrorCode = "INVITE_INVALID"
	InternalError       ErrorCode = "INTERNAL_ERROR"
)

var errorDefaults = map[ErrorCode]struct {
	status  int
	message string
}{
	ValidationError:     {http.StatusBadRequest, "请检查提交的字段"},
	Unauthenticated:     {http.StatusUnauthorized, "请重新登录"},
	HouseholdForbidden:  {http.StatusForbidden, "没有该家庭的访问权限"},
	ResourceNotFound:    {http.StatusNotFound, "资源不存在"},
	RevisionConflict:    {http.StatusConflict, "内容已被修改，请刷新后重试"},
	IdempotencyConflict: {http.StatusConflict, "同一请求号已用于其他提交"},
	EmptyDraft:          {http.StatusConflict, "请先向草稿添加菜谱"},
	RecipeNameTaken:     {http.StatusConflict, "家中已有同名菜谱"},
	InviteInvalid:       {http.StatusGone, "邀请已失效，请联系家人重新分享"},
	InternalError:       {http.StatusInternalServerError, "服务暂时不可用"},
}

type ErrorDetail struct {
	Field           string `json:"field"`
	Issue           string `json:"issue,omitempty"`
	CurrentRevision int64  `json:"current_revision,omitempty"`
}

// Fail writes the public error and aborts the Gin chain. The calling handler must return.
func Fail(c *gin.Context, code ErrorCode, details ...ErrorDetail) {
	spec, known := errorDefaults[code]
	if !known || code == InternalError {
		code = InternalError
		spec = errorDefaults[code]
		details = nil
	}
	if details == nil {
		details = []ErrorDetail{}
	}
	c.AbortWithStatusJSON(spec.status, struct {
		response
		Details []ErrorDetail `json:"details"`
	}{
		response: response{string(code), spec.message, nil, TraceID(c.Request.Context())},
		Details:  details,
	})
}
