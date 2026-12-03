package api

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type imageStorage interface {
	Name() string
	ReadURL(string) string
	Authorize(context.Context, string, string, int64, time.Time) (string, string, error)
	Stat(context.Context, string) (string, int64, error)
}

func (b Business) issueImage(c *gin.Context) {
	var in struct {
		Mime string `json:"mime_type" binding:"required,oneof=image/jpeg image/png image/webp"`
		Size int64  `json:"size" binding:"gte=1,lte=8388608"`
	}
	if !BindJSON(c, &in) {
		return
	}
	if b.Images == nil {
		Fail(c, InternalError)
		return
	}
	ctx := c.Request.Context()
	value, err := token()
	if err != nil {
		Fail(c, InternalError)
		return
	}
	key := "xh/photos/" + value
	expires := time.Now().UTC().Add(10 * time.Minute).Truncate(time.Second)
	endpoint, signed, err := b.Images.Authorize(ctx, key, in.Mime, in.Size, expires)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	res, err := b.DB.ExecContext(ctx, `INSERT INTO image_upload(user_id,storage_bucket,object_key,read_url,mime_type,byte_size,expires_at)
 VALUES(?,?,?,?,?,?,?)`, c.GetString("user_id"), b.Images.Name(), key, b.Images.ReadURL(key), in.Mime, in.Size, expires)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		Fail(c, InternalError)
		return
	}
	Created(c, "可以上传", gin.H{"id": strconv.FormatInt(id, 10), "object_key": key, "upload_url": endpoint, "upload_token": signed, "expires_at": expires})
}

func (b Business) completeImage(c *gin.Context) {
	id := c.Param("id")
	if !validID(id) {
		Fail(c, ValidationError, ErrorDetail{Field: "id", Issue: "图片 ID 格式无效"})
		return
	}
	if b.Images == nil {
		Fail(c, InternalError)
		return
	}
	ctx := c.Request.Context()
	tx, err := b.DB.BeginTxx(ctx, nil)
	if err != nil {
		Fail(c, InternalError)
		return
	}
	defer tx.Rollback()
	var key, url, mime string
	var size int64
	var confirmed bool
	err = tx.QueryRowContext(ctx, `SELECT object_key,read_url,mime_type,byte_size,confirmed_at IS NOT NULL FROM image_upload
 WHERE id=? AND user_id=? AND storage_bucket=? AND reclaiming_at IS NULL FOR UPDATE`, id, c.GetString("user_id"), b.Images.Name()).Scan(&key, &url, &mime, &size, &confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		Fail(c, ResourceNotFound)
		return
	}
	if err != nil {
		Fail(c, InternalError)
		return
	}
	if !confirmed {
		actual, length, err := b.Images.Stat(ctx, key)
		if err != nil {
			Fail(c, InternalError)
			return
		}
		if length != size || actual != mime {
			Fail(c, ValidationError, ErrorDetail{Field: "file", Issue: "图片大小或格式与授权不符，请重新选择"})
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE image_upload SET confirmed_at=UTC_TIMESTAMP(6) WHERE id=?", id); err != nil {
			Fail(c, InternalError)
			return
		}
	}
	if tx.Commit() != nil {
		Fail(c, InternalError)
		return
	}
	OK(c, "上传成功", gin.H{"object_key": key, "read_url": url})
}
