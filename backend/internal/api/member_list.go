package api

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func pageBounds(c *gin.Context, scope string) (int, string, bool) {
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
	if err != nil || !ok || prefix != scope || !validID(id) {
		Fail(c, ValidationError, ErrorDetail{Field: "cursor", Issue: "分页游标无效"})
		return 0, "", false
	}
	return limit, id, true
}
func nextCursor(scope, id string) *string {
	cursor := base64.RawURLEncoding.EncodeToString([]byte(scope + "/" + id))
	return &cursor
}
func listMembers(c *gin.Context, s householdScope) (int, any, error) {
	scope := "members:" + s.id
	limit, after, ok := pageBounds(c, scope)
	if !ok {
		return 0, nil, nil
	}
	var rows []member
	err := s.tx.SelectContext(s.ctx, &rows, `SELECT user_id,display_name,cooking_bio FROM household_member
 WHERE household_id=? AND left_at IS NULL AND user_id>? ORDER BY user_id LIMIT ?`, s.id, after, limit+1)
	if err != nil {
		return 0, nil, err
	}
	var cursor *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor = nextCursor(scope, rows[limit-1].UserID)
	}
	return 200, Page(rows, cursor), nil
}
