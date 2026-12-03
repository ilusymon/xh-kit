package api

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
)

func (b Business) joinInvite(c *gin.Context) {
	var in struct {
		Token   string `json:"token" binding:"required,len=43"`
		Display string `json:"display_name" binding:"required,max=128"`
	}
	if !BindJSON(c, &in) {
		return
	}
	in.Display = strings.TrimSpace(in.Display)
	if in.Display == "" {
		Fail(c, ValidationError, ErrorDetail{Field: "display_name", Issue: "请填写家庭称呼"})
		return
	}
	ctx, user := c.Request.Context(), c.GetString("user_id")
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
	inv, err := findInvite(ctx, tx, in.Token)
	if err != nil {
		inviteError(c, err)
		return
	}
	var active bool
	err = tx.GetContext(ctx, &active, "SELECT left_at IS NULL FROM household_member WHERE household_id=? AND user_id=? FOR UPDATE", inv.HouseholdID, user)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, "INSERT INTO household_member(household_id,user_id,display_name) VALUES(?,?,?)", inv.HouseholdID, user, in.Display)
	case err == nil && !active:
		_, err = tx.ExecContext(ctx, "UPDATE household_member SET display_name=?,joined_at=UTC_TIMESTAMP(6),left_at=NULL WHERE household_id=? AND user_id=?", in.Display, inv.HouseholdID, user)
	}
	if err != nil {
		Fail(c, InternalError)
		return
	}
	if saveSelection(householdScope{ctx, tx, inv.HouseholdID, user}) != nil || tx.Commit() != nil {
		Fail(c, InternalError)
		return
	}
	data := gin.H{"household_id": inv.HouseholdID}
	if active {
		OK(c, "已在家庭中", data)
		return
	}
	Created(c, "已加入家庭", data)
}
