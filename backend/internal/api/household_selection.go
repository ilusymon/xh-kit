package api

import "github.com/gin-gonic/gin"

func selectHousehold(_ *gin.Context, s householdScope) (int, any, error) {
	err := saveSelection(s)
	return 200, gin.H{"id": s.id}, err
}
func saveSelection(s householdScope) error {
	_, err := s.tx.ExecContext(s.ctx, `INSERT INTO household_selection(user_id,household_id) VALUES(?,?)
 ON DUPLICATE KEY UPDATE household_id=?`, s.user, s.id, s.id)
	return err
}

func (b Business) listHouseholds(c *gin.Context) {
	user := c.GetString("user_id")
	scope := "homes:" + user
	limit, after, ok := pageBounds(c, scope)
	if !ok {
		return
	}
	var rows []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	err := b.DB.SelectContext(c.Request.Context(), &rows, `SELECT h.id,h.name FROM household h JOIN household_member m ON m.household_id=h.id
 WHERE m.user_id=? AND m.left_at IS NULL AND h.id>? ORDER BY h.id LIMIT ?`, user, after, limit+1)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	var cursor *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor = nextCursor(scope, rows[limit-1].ID)
	}
	OK(c, "成功", Page(rows, cursor))
}
