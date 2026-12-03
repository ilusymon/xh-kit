package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

const Prefix = "/api/v1"
const businessTimeout = 10 * time.Second
const panicStackKey = "api.panic_stack"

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
	recovery := gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		// Panic values may contain credentials; record the type and call stack instead.
		_ = c.Error(fmt.Errorf("panic recovered (%T)", recovered))
		c.Set(panicStackKey, string(debug.Stack()))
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
		entry := logger.WithFields(logrus.Fields{
			"trace_id": traceID, "method": c.Request.Method, "route": c.FullPath(),
			"status": c.Writer.Status(), "duration_ms": time.Since(start).Milliseconds(),
		})
		if len(c.Errors) > 0 {
			messages := make([]string, 0, len(c.Errors))
			for _, failure := range c.Errors {
				messages = append(messages, diagnosticMessage(failure.Err))
			}
			entry = entry.WithField("error", strings.Join(messages, "; "))
		}
		if stack, ok := c.Get(panicStackKey); ok {
			entry = entry.WithField("stack", stack)
		}
		if c.Writer.Status() >= http.StatusInternalServerError || len(c.Errors) > 0 {
			entry.Error("business request")
		} else {
			entry.Info("business request")
		}
	}
}

func diagnosticMessage(err error) string {
	message := err.Error()
	var upstream *url.Error
	if errors.As(err, &upstream) && upstream.URL != "" {
		// Outbound URLs can carry WeChat secrets and one-time login codes.
		message = strings.ReplaceAll(message, upstream.URL, "[redacted URL]")
	}
	return message
}
