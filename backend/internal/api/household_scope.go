package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

type householdScope struct {
	ctx      context.Context
	tx       *sqlx.Tx
	id, user string
}
type householdAction func(*gin.Context, householdScope) (int, any, error)

func validID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func (b Business) inHousehold(action householdAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("household_id")
		if !validID(id) {
			Fail(c, ValidationError, ErrorDetail{Field: "household_id", Issue: "家庭 ID 格式无效"})
			return
		}
		ctx := c.Request.Context()
		user := c.GetString("user_id")
		tx, err := b.DB.BeginTxx(ctx, nil)
		if err != nil {
			Fail(c, InternalError)
			return
		}
		defer tx.Rollback()
		var member string
		err = tx.GetContext(ctx, &member, "SELECT user_id FROM household_member WHERE household_id=? AND user_id=? AND left_at IS NULL FOR SHARE", id, user)
		if errors.Is(err, sql.ErrNoRows) {
			Fail(c, HouseholdForbidden)
			return
		}
		if err != nil {
			Fail(c, InternalError)
			return
		}
		status, data, err := action(c, householdScope{ctx, tx, id, user})
		if c.IsAborted() {
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			Fail(c, ResourceNotFound)
			return
		}
		if err != nil || tx.Commit() != nil {
			Fail(c, InternalError)
			return
		}
		if status == http.StatusCreated {
			Created(c, "已创建", data)
			return
		}
		OK(c, "成功", data)
	}
}

func readHousehold(_ *gin.Context, s householdScope) (int, any, error) {
	h := household{ID: s.id}
	if err := s.tx.GetContext(s.ctx, &h.Name, "SELECT name FROM household WHERE id=?", s.id); err != nil {
		return 0, nil, err
	}
	err := loadPantry(s.ctx, s.tx, &h)
	return 200, h, err
}

type member struct {
	UserID  string `db:"user_id" json:"user_id"`
	Display string `db:"display_name" json:"display_name"`
	Bio     string `db:"cooking_bio" json:"cooking_bio"`
}

func readMember(c *gin.Context, s householdScope) (int, any, error) {
	id := c.Param("user_id")
	if !validID(id) {
		Fail(c, ValidationError, ErrorDetail{Field: "user_id", Issue: "成员 ID 格式无效"})
		return 0, nil, nil
	}
	var m member
	err := s.tx.GetContext(s.ctx, &m, `SELECT user_id,display_name,cooking_bio FROM household_member
 WHERE household_id=? AND user_id=? AND left_at IS NULL`, s.id, id)
	return 200, m, err
}
