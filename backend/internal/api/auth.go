package api

import (
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"strings"
)

func (b Business) authenticate(c *gin.Context) {
	scheme, value, ok := strings.Cut(c.GetHeader("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(value) != 43 {
		Fail(c, Unauthenticated)
		return
	}
	if b.DB == nil {
		Fail(c, InternalError)
		return
	}
	var user string
	err := b.DB.GetContext(c.Request.Context(), &user, "SELECT user_id FROM business_session WHERE token_hash=? AND expires_at>UTC_TIMESTAMP(6)", digest(value))
	if errors.Is(err, sql.ErrNoRows) {
		Fail(c, Unauthenticated)
		return
	}
	if err != nil {
		Fail(c, InternalError)
		return
	}
	c.Set("user_id", user)
}
