package photos

import (
	"context"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
)

func insertUpload(ctx context.Context, db *sqlx.DB, user, bucket, key, url, mime string, size int64, expires time.Time) (string, error) {
	result, err := db.ExecContext(ctx, `INSERT INTO image_upload(user_id,storage_bucket,object_key,read_url,mime_type,byte_size,expires_at)
 VALUES(?,?,?,?,?,?,?)`, user, bucket, key, url, mime, size, expires)
	if err != nil {
		return "", err
	}
	id, err := result.LastInsertId()
	return strconv.FormatInt(id, 10), err
}

func lockUpload(ctx context.Context, tx *sqlx.Tx, id, user, bucket string) (upload, error) {
	var stored upload
	err := tx.QueryRowContext(ctx, `SELECT object_key,read_url,mime_type,byte_size,confirmed_at IS NOT NULL FROM image_upload
 WHERE id=? AND user_id=? AND storage_bucket=? AND reclaiming_at IS NULL FOR UPDATE`, id, user, bucket).
		Scan(&stored.ObjectKey, &stored.ReadURL, &stored.mime, &stored.size, &stored.confirmed)
	return stored, err
}

func confirmUpload(ctx context.Context, tx *sqlx.Tx, id string) error {
	_, err := tx.ExecContext(ctx, "UPDATE image_upload SET confirmed_at=UTC_TIMESTAMP(6) WHERE id=?", id)
	return err
}

func lockReclaimableUpload(ctx context.Context, tx *sqlx.Tx, id int64, bucket string, cutoff time.Time) (string, error) {
	var key string
	err := tx.GetContext(ctx, &key, `SELECT object_key FROM image_upload WHERE id=? AND storage_bucket=?
 AND reclaimed_at IS NULL AND next_check_at<=UTC_TIMESTAMP(6) AND expires_at<UTC_TIMESTAMP(6)
 AND COALESCE(confirmed_at,created_at)<? FOR UPDATE SKIP LOCKED`, id, bucket, cutoff)
	return key, err
}

func uploadReferenced(ctx context.Context, tx *sqlx.Tx, key string) (bool, error) {
	var used bool
	err := tx.GetContext(ctx, &used, `SELECT EXISTS(SELECT 1 FROM recipe WHERE cover_key=?)
 OR EXISTS(SELECT 1 FROM note WHERE cover_key=?) OR EXISTS(SELECT 1 FROM cook_run_dish WHERE cover_key=?)
 OR EXISTS(SELECT 1 FROM meal_completion_dish WHERE cover_key=?)
 OR EXISTS(SELECT 1 FROM app_user WHERE avatar_key=?)`, key, key, key, key, key)
	return used, err
}

func postponeReclamation(ctx context.Context, tx *sqlx.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE image_upload SET next_check_at=UTC_TIMESTAMP(6)+INTERVAL 1 HOUR WHERE id=?", id)
	return err
}

func claimReclamation(ctx context.Context, tx *sqlx.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE image_upload SET reclaiming_at=COALESCE(reclaiming_at,UTC_TIMESTAMP(6)),
  next_check_at=UTC_TIMESTAMP(6)+INTERVAL 1 MINUTE WHERE id=?`, id)
	return err
}

func eligibleUploads(ctx context.Context, db *sqlx.DB, bucket string, cutoff time.Time) ([]int64, error) {
	var ids []int64
	err := db.SelectContext(ctx, &ids, `SELECT id FROM image_upload WHERE storage_bucket=? AND reclaimed_at IS NULL
 AND next_check_at<=UTC_TIMESTAMP(6) AND expires_at<UTC_TIMESTAMP(6) AND COALESCE(confirmed_at,created_at)<?
 ORDER BY next_check_at,id LIMIT 100`, bucket, cutoff)
	return ids, err
}

func markReclaimed(ctx context.Context, db *sqlx.DB, id int64) error {
	_, err := db.ExecContext(ctx, "UPDATE image_upload SET reclaimed_at=UTC_TIMESTAMP(6) WHERE id=? AND reclaiming_at IS NOT NULL AND reclaimed_at IS NULL", id)
	return err
}
