package router

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/sirupsen/logrus"

	httpapi "xh_kit/backend/internal/api"
	"xh_kit/backend/internal/community"
	"xh_kit/backend/internal/household"
	"xh_kit/backend/internal/logging"
	"xh_kit/backend/internal/meal"
	"xh_kit/backend/internal/photos"
	"xh_kit/backend/internal/recipe"
	"xh_kit/backend/internal/session"
	"xh_kit/backend/internal/shopping"
)

type Pinger interface{ PingContext(context.Context) error }

type Business struct {
	DB               *sqlx.DB
	AppID, AppSecret string
	Images           photos.Storage
	HTTPClient       session.HTTPClient
	Logger           *logrus.Logger
}

func Router(db Pinger) *gin.Engine { return Business{}.Router(db) }

func (b Business) Router(db Pinger) *gin.Engine {
	logger := b.Logger
	if logger == nil {
		logger = logrus.New()
		logging.Configure(logger, "development")
	}
	client := b.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	validator := httpapi.NewValidator()

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(httpapi.Requests(logger))
	r.NoRoute(func(c *gin.Context) {
		if httpapi.IsBusinessPath(c.Request.URL.Path) {
			httpapi.Fail(c, httpapi.ResourceNotFound)
		}
	})
	public := r.Group(httpapi.Prefix)
	sessions := session.NewHandler(b.DB, b.AppID, b.AppSecret, client, validator, logger)
	private := public.Group("", sessions.Authenticate)
	sessions.Register(public, private)
	household.NewHandler(b.DB, validator).Register(private)
	photos.NewHandler(b.DB, b.Images, validator).Register(private)
	recipe.NewHandler(b.DB, b.Images, validator).Register(private)
	meal.NewHandler(b.DB, b.Images, validator).Register(private)
	shopping.NewHandler(b.DB, validator).Register(private)
	guests := public.Group("", func(c *gin.Context) {
		if c.GetHeader("Authorization") != "" {
			sessions.Authenticate(c)
			if c.IsAborted() {
				return
			}
		}
		if b.DB == nil {
			httpapi.Fail(c, httpapi.InternalError)
			return
		}
	})
	community.NewHandler(b.DB, b.Images, validator).Register(guests, private)
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if db != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := db.PingContext(ctx); err != nil {
				c.JSON(503, gin.H{"status": "unavailable"})
				return
			}
		}
		c.JSON(200, gin.H{"status": "ready"})
	})
	return r
}
