package photos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/token"
)

// Storage is consumed by the upload service for authorization and confirmation.
type Storage interface {
	Name() string
	ReadURL(string) string
	Authorize(context.Context, string, string, int64, time.Time) (string, string, error)
	Stat(context.Context, string) (string, int64, error)
}

type service struct {
	db      *sqlx.DB
	storage Storage
}

func (s service) issue(ctx context.Context, user, mime string, size int64) (UploadGrant, error) {
	if s.storage == nil || s.db == nil {
		return UploadGrant{}, errors.New("image upload is not configured")
	}
	value, err := token.New()
	if err != nil {
		return UploadGrant{}, err
	}
	key := "xh/photos/" + value
	expires := time.Now().UTC().Add(10 * time.Minute).Truncate(time.Second)
	endpoint, signed, err := s.storage.Authorize(ctx, key, mime, size, expires)
	if err != nil {
		return UploadGrant{}, err
	}
	id, err := insertUpload(ctx, s.db, user, s.storage.Name(), key, s.storage.ReadURL(key), mime, size, expires)
	if err != nil {
		return UploadGrant{}, err
	}
	return UploadGrant{ID: id, ObjectKey: key, UploadURL: endpoint, UploadToken: signed, ExpiresAt: expires}, nil
}

func (s service) complete(ctx context.Context, user, id string) (Photo, error) {
	if s.storage == nil || s.db == nil {
		return Photo{}, errors.New("image upload is not configured")
	}
	return database.InTx(ctx, s.db, nil, func(tx *sqlx.Tx) (Photo, error) {
		stored, err := lockUpload(ctx, tx, id, user, s.storage.Name())
		if errors.Is(err, sql.ErrNoRows) {
			return Photo{}, fmt.Errorf("confirm image: %w", apperr.ErrNotFound)
		}
		if err != nil {
			return Photo{}, err
		}
		if !stored.confirmed {
			mime, size, err := s.storage.Stat(ctx, stored.ObjectKey)
			if err != nil {
				return Photo{}, err
			}
			if mime != stored.mime || size != stored.size {
				return Photo{}, &apperr.ValidationError{Field: "file", Reason: "图片大小或格式与授权不符，请重新选择"}
			}
			if err := confirmUpload(ctx, tx, id); err != nil {
				return Photo{}, err
			}
		}
		return stored.Photo, nil
	})
}

type objectDeleter interface {
	Name() string
	Delete(context.Context, string) error
}

// Commit the claim before deleting the stored object. Database triggers protect
// references between that commit and deletion, including retries after a crash.
func claim(ctx context.Context, db *sqlx.DB, id int64, bucket string, cutoff time.Time) (string, error) {
	return database.InTx(ctx, db, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, func(tx *sqlx.Tx) (string, error) {
		key, err := lockReclaimableUpload(ctx, tx, id, bucket, cutoff)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		used, err := uploadReferenced(ctx, tx, key)
		if err != nil {
			return "", err
		}
		if used {
			return "", postponeReclamation(ctx, tx, id)
		}
		return key, claimReclamation(ctx, tx, id)
	})
}

// Collect reclaims one bounded batch of unused images.
func Collect(ctx context.Context, db *sqlx.DB, bucket objectDeleter, retention time.Duration) (int, error) {
	cutoff := time.Now().UTC().Add(-retention)
	ids, err := eligibleUploads(ctx, db, bucket.Name(), cutoff)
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
				err = markReclaimed(ctx, db, id)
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
