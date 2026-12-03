package photos

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jmoiron/sqlx"
	"github.com/sirupsen/logrus"
	"time"
)

type objectDeleter interface {
	Name() string
	Delete(context.Context, string) error
}

// The storage call follows a committed claim. Triggers prevent a new reference
// between that commit and deletion, even across crashes or concurrent workers.
func claim(ctx context.Context, db *sqlx.DB, id int64, bucket string, cutoff time.Time) (string, error) {
	tx, err := db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var key string
	err = tx.GetContext(ctx, &key, `SELECT object_key FROM image_upload WHERE id=? AND storage_bucket=?
 AND reclaimed_at IS NULL AND next_check_at<=UTC_TIMESTAMP(6) AND expires_at<UTC_TIMESTAMP(6)
 AND COALESCE(confirmed_at,created_at)<? FOR UPDATE SKIP LOCKED`, id, bucket, cutoff)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var used bool
	err = tx.GetContext(ctx, &used, `SELECT EXISTS(SELECT 1 FROM recipe WHERE cover_key=?)
 OR EXISTS(SELECT 1 FROM note WHERE cover_key=?) OR EXISTS(SELECT 1 FROM cook_run_dish WHERE cover_key=?)
 OR EXISTS(SELECT 1 FROM app_user WHERE avatar_key=?)`, key, key, key, key)
	if err != nil {
		return "", err
	}
	if used {
		_, err = tx.ExecContext(ctx, "UPDATE image_upload SET next_check_at=UTC_TIMESTAMP(6)+INTERVAL 1 HOUR WHERE id=?", id)
		key = ""
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE image_upload SET reclaiming_at=COALESCE(reclaiming_at,UTC_TIMESTAMP(6)),
  next_check_at=UTC_TIMESTAMP(6)+INTERVAL 1 MINUTE WHERE id=?`, id)
	}
	if err != nil {
		return "", err
	}
	return key, tx.Commit()
}

func collect(ctx context.Context, db *sqlx.DB, bucket objectDeleter, retention time.Duration) (int, error) {
	cutoff := time.Now().UTC().Add(-retention)
	var ids []int64
	err := db.SelectContext(ctx, &ids, `SELECT id FROM image_upload WHERE storage_bucket=? AND reclaimed_at IS NULL
 AND next_check_at<=UTC_TIMESTAMP(6) AND expires_at<UTC_TIMESTAMP(6) AND COALESCE(confirmed_at,created_at)<?
 ORDER BY next_check_at,id LIMIT 100`, bucket.Name(), cutoff)
	if err != nil {
		return 0, err
	}
	var removed int
	var failures []error
	for _, id := range ids {
		if ctx.Err() != nil {
			return removed, ctx.Err()
		}
		key, err := claim(ctx, db, id, bucket.Name(), cutoff)
		if err == nil && key != "" {
			callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err = bucket.Delete(callCtx, key)
			cancel()
			if err == nil {
				_, err = db.ExecContext(ctx, "UPDATE image_upload SET reclaimed_at=UTC_TIMESTAMP(6) WHERE id=? AND reclaiming_at IS NOT NULL AND reclaimed_at IS NULL", id)
				if err == nil {
					removed++
				}
			}
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return removed, errors.Join(failures...)
}

func RunCollector(ctx context.Context, db *sqlx.DB, bucket objectDeleter, retention time.Duration) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		removed, err := collect(ctx, db, bucket, retention)
		if err != nil && ctx.Err() == nil {
			logrus.Warn("image cleanup incomplete; eligible objects will be retried")
		}
		if removed > 0 {
			logrus.WithField("count", removed).Info("unused images reclaimed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
