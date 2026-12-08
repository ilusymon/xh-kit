package api

import (
	"net/http"
	"runtime/debug"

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
	ValidationError           ErrorCode = "VALIDATION_ERROR"
	Unauthenticated           ErrorCode = "UNAUTHENTICATED"
	HouseholdForbidden        ErrorCode = "HOUSEHOLD_FORBIDDEN"
	HouseholdOwnerRequired    ErrorCode = "HOUSEHOLD_OWNER_REQUIRED"
	HouseholdOwnerCannotLeave ErrorCode = "HOUSEHOLD_OWNER_CANNOT_LEAVE"
	ResourceNotFound          ErrorCode = "RESOURCE_NOT_FOUND"
	RevisionConflict          ErrorCode = "REVISION_CONFLICT"
	IdempotencyConflict       ErrorCode = "IDEMPOTENCY_CONFLICT"
	EmptyDraft                ErrorCode = "EMPTY_DRAFT"
	RecipeNameTaken           ErrorCode = "RECIPE_NAME_TAKEN"
	MealCompleted             ErrorCode = "MEAL_COMPLETED"
	InviteInvalid             ErrorCode = "INVITE_INVALID"
	InternalError             ErrorCode = "INTERNAL_ERROR"
)

func errorDefaults(code ErrorCode) (int, string, bool) {
	switch code {
	case ValidationError:
		return http.StatusBadRequest, "请检查提交的字段", true
	case Unauthenticated:
		return http.StatusUnauthorized, "请重新登录", true
	case HouseholdForbidden:
		return http.StatusForbidden, "没有该家庭的访问权限", true
	case HouseholdOwnerRequired:
		return http.StatusForbidden, "只有家庭创建人可以解散家庭", true
	case HouseholdOwnerCannotLeave:
		return http.StatusConflict, "创建人不能直接退出家庭，请使用解散家庭", true
	case ResourceNotFound:
		return http.StatusNotFound, "资源不存在", true
	case RevisionConflict:
		return http.StatusConflict, "内容已被修改，请刷新后重试", true
	case IdempotencyConflict:
		return http.StatusConflict, "同一请求号已用于其他提交", true
	case EmptyDraft:
		return http.StatusConflict, "请先向草稿添加菜谱", true
	case RecipeNameTaken:
		return http.StatusConflict, "家中已有同名菜谱", true
	case MealCompleted:
		return http.StatusConflict, "该餐次已完成，不能再改菜", true
	case InviteInvalid:
		return http.StatusGone, "邀请已失效，请联系家人重新分享", true
	default:
		return http.StatusInternalServerError, "服务暂时不可用", false
	}
}

type ErrorDetail struct {
	Field           string `json:"field"`
	Issue           string `json:"issue,omitempty"`
	CurrentRevision int64  `json:"current_revision,omitempty"`
}

// Fail writes the public error and aborts the Gin chain. The calling handler must return.
func Fail(c *gin.Context, code ErrorCode, details ...ErrorDetail) {
	status, message, known := errorDefaults(code)
	if !known {
		code = InternalError
		details = nil
	}
	if details == nil {
		details = []ErrorDetail{}
	}
	if status >= http.StatusInternalServerError {
		if _, captured := c.Get(errorStackKey); !captured {
			// Ordinary Go errors have no origin stack; capture the responding handler before it returns.
			c.Set(errorStackKey, string(debug.Stack()))
		}
	}
	c.AbortWithStatusJSON(status, struct {
		response
		Details []ErrorDetail `json:"details"`
	}{
		response: response{string(code), message, nil, TraceID(c.Request.Context())},
		Details:  details,
	})
}
