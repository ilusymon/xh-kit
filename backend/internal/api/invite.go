package api

import (
	"context"
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"time"
)

type invitation struct {
	HouseholdID   string    `json:"household_id" db:"household_id"`
	HouseholdName string    `json:"household_name" db:"household_name"`
	InviterName   string    `json:"inviter_name" db:"inviter_name"`
	Expires       time.Time `json:"expires_at" db:"expires_at"`
	Token         string    `json:"token,omitempty" db:"-"`
}

func createInvite(_ *gin.Context, s householdScope) (int, any, error) {
	value, err := token()
	if err != nil {
		return 0, nil, err
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	_, err = s.tx.ExecContext(s.ctx, "INSERT INTO household_invite(token_hash,household_id,invited_by,expires_at) VALUES(?,?,?,?)", digest(value), s.id, s.user, expires)
	if err != nil {
		return 0, nil, err
	}
	inv, err := findInvite(s.ctx, s.tx, value)
	inv.Token = value
	return 201, inv, err
}
func findInvite(ctx context.Context, q sqlx.QueryerContext, value string) (invitation, error) {
	var inv invitation
	err := sqlx.GetContext(ctx, q, &inv, `SELECT h.id AS household_id,h.name AS household_name,m.display_name AS inviter_name,i.expires_at
 FROM household_invite i JOIN household h ON h.id=i.household_id
 JOIN household_member m ON m.household_id=i.household_id AND m.user_id=i.invited_by
 WHERE i.token_hash=? AND i.expires_at>UTC_TIMESTAMP(6) AND i.revoked_at IS NULL AND m.left_at IS NULL FOR SHARE`, digest(value))
	return inv, err
}
func inviteError(c *gin.Context, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		Fail(c, InviteInvalid)
		return
	}
	Fail(c, InternalError)
}
func (b Business) previewInvite(c *gin.Context) {
	var in struct {
		Token string `json:"token" binding:"required,len=43"`
	}
	if !BindJSON(c, &in) {
		return
	}
	inv, err := findInvite(c.Request.Context(), b.DB, in.Token)
	if err != nil {
		inviteError(c, err)
		return
	}
	OK(c, "成功", inv)
}
