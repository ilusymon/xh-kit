package api

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

type household struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Pantry []string `json:"pantry" db:"-"`
}

func firstHousehold(ctx context.Context, tx *sqlx.Tx, user string) (*household, error) {
	var h household
	err := tx.GetContext(ctx, &h, `SELECT h.id,h.name FROM household h JOIN household_member m ON m.household_id=h.id
 LEFT JOIN household_selection hs ON hs.user_id=m.user_id AND hs.household_id=h.id
 WHERE m.user_id=? AND m.left_at IS NULL ORDER BY (hs.user_id IS NOT NULL) DESC,h.id LIMIT 1`, user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, loadPantry(ctx, tx, &h)
}

func loadPantry(ctx context.Context, tx *sqlx.Tx, h *household) error {
	h.Pantry = []string{}
	return tx.SelectContext(ctx, &h.Pantry, `SELECT i.name FROM household_pantry p JOIN ingredient i ON i.id=p.ingredient_id
 WHERE p.household_id=? ORDER BY i.id`, h.ID)
}

func (b Business) currentHousehold(c *gin.Context) {
	ctx := c.Request.Context()
	tx, err := b.DB.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		Fail(c, InternalError)
		return
	}
	defer tx.Rollback()
	h, err := firstHousehold(ctx, tx, c.GetString("user_id"))
	if err != nil {
		Fail(c, InternalError)
		return
	}
	OK(c, "成功", h)
}
func (b Business) createHousehold(c *gin.Context) {
	var in struct {
		Name    string `json:"name" binding:"required,max=128"`
		Display string `json:"display_name" binding:"required,max=128"`
	}
	if !BindJSON(c, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Display = strings.TrimSpace(in.Display)
	if in.Name == "" {
		Fail(c, ValidationError, ErrorDetail{Field: "name", Issue: "请填写家庭名"})
		return
	}
	if in.Display == "" {
		Fail(c, ValidationError, ErrorDetail{Field: "display_name", Issue: "请填写家庭称呼"})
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
	var locked string
	if err = tx.GetContext(ctx, &locked, "SELECT id FROM app_user WHERE id=? FOR UPDATE", user); err != nil {
		Fail(c, InternalError)
		return
	}
	h, err := firstHousehold(ctx, tx, user)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	if h != nil {
		OK(c, "已有家庭", h)
		return
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO household(name) VALUES(?)", in.Name)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		Fail(c, InternalError)
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO household_member(household_id,user_id,display_name) VALUES(?,?,?)", id, user, in.Display)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO household_pantry(household_id,ingredient_id) SELECT ?,id FROM ingredient WHERE default_pantry=1", id)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	h, err = firstHousehold(ctx, tx, user)
	if err != nil || h == nil || h.ID != strconv.FormatInt(id, 10) || tx.Commit() != nil {
		Fail(c, InternalError)
		return
	}
	Created(c, "已创建", h)
}
