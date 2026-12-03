package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

const Prefix = "/api/v1"
const businessTimeout = 10 * time.Second

func IsBusinessPath(path string) bool {
	return path == Prefix || strings.HasPrefix(path, Prefix+"/")
}

type traceIDKey struct{}

func TraceID(ctx context.Context) string {
	id, _ := ctx.Value(traceIDKey{}).(string)
	return id
}

func Requests(logger *logrus.Logger) gin.HandlerFunc {
	// Gin's default recovery dumps request headers. Business requests log only the fields below.
	recovery := gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		if c.Writer.Written() {
			c.Abort()
			return
		}
		Fail(c, InternalError)
	})
	return func(c *gin.Context) {
		if !IsBusinessPath(c.Request.URL.Path) {
			return
		}
		start := time.Now()
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			panic("cannot generate request identifier")
		}
		traceID := hex.EncodeToString(id[:])
		ctx, cancel := context.WithTimeout(c.Request.Context(), businessTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(context.WithValue(ctx, traceIDKey{}, traceID))
		c.Header("X-Request-ID", traceID)
		recovery(c)
		logger.WithFields(logrus.Fields{
			"trace_id": traceID, "method": c.Request.Method, "route": c.FullPath(),
			"status": c.Writer.Status(), "duration_ms": time.Since(start).Milliseconds(),
		}).Info("business request")
	}
}
