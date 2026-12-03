package photos

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/sirupsen/logrus"
)

func RunCollector(ctx context.Context, db *sqlx.DB, bucket objectDeleter, retention time.Duration, logger *logrus.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		removed, err := Collect(ctx, db, bucket, retention)
		if err != nil && ctx.Err() == nil {
			logger.Warn("image cleanup incomplete; eligible objects will be retried")
		}
		if removed > 0 {
			logger.WithField("count", removed).Info("unused images reclaimed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
