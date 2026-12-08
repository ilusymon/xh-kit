package api

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func PageBounds(c *gin.Context, scope string) (int, string, bool) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		Fail(c, ValidationError, ErrorDetail{Field: "limit", Issue: "范围为 1–100"})
		return 0, "", false
	}
	cursor, exists := c.GetQuery("cursor")
	if !exists && !c.Request.URL.Query().Has("cursor") {
		return limit, "0", true
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	prefix, id, ok := strings.Cut(string(raw), "/")
	if err != nil || !ok || prefix != scope || !ValidID(id) {
		Fail(c, ValidationError, ErrorDetail{Field: "cursor", Issue: "分页游标无效"})
		return 0, "", false
	}
	return limit, id, true
}

func nextCursor(scope, id string) *string {
	cursor := base64.RawURLEncoding.EncodeToString([]byte(scope + "/" + id))
	return &cursor
}

// ValidID checks the canonical decimal representation required for resource IDs.
func ValidID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

// PathID validates canonical string IDs before a handler passes them to the domain.
func PathID(c *gin.Context, field, issue string) (string, bool) {
	id := c.Param(field)
	if !ValidID(id) {
		Fail(c, ValidationError, ErrorDetail{Field: field, Issue: issue})
		return "", false
	}
	return id, true
}

// CursorPage trims the extra row fetched to determine whether another page exists.
func CursorPage[T any](rows []T, limit int, scope string, id func(T) string) gin.H {
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		next = nextCursor(scope, id(rows[limit-1]))
	}
	return Page(rows, next)
}
