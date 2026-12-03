package session

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
)

func activeUser(ctx context.Context, db *sqlx.DB, hash []byte) (string, error) {
	var id string
	err := db.GetContext(ctx, &id, "SELECT user_id FROM business_session WHERE token_hash=? AND expires_at>UTC_TIMESTAMP(6)", hash)
	return id, err
}

func findOrCreateUser(ctx context.Context, tx *sqlx.Tx, appID, openID string) (string, error) {
	_, err := tx.ExecContext(ctx, `INSERT INTO app_user(wx_appid,wx_openid,nickname) VALUES(?,?,'家庭成员')
 ON DUPLICATE KEY UPDATE id=id`, appID, openID)
	if err != nil {
		return "", err
	}
	var id string
	err = tx.GetContext(ctx, &id, "SELECT id FROM app_user WHERE wx_appid=? AND wx_openid=?", appID, openID)
	return id, err
}

func saveSession(ctx context.Context, tx *sqlx.Tx, id string, hash []byte, expires time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO business_session(user_id,token_hash,expires_at) VALUES(?,?,?)
 ON DUPLICATE KEY UPDATE token_hash=?,expires_at=?`, id, hash, expires, hash, expires)
	return err
}
