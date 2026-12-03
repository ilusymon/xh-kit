package api

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

type Pinger interface{ PingContext(context.Context) error }

func Router(db Pinger) *gin.Engine { return Business{}.Router(db) }

func (b Business) Router(db Pinger) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(businessRequests())
	r.NoRoute(func(c *gin.Context) {
		if isBusinessPath(c.Request.URL.Path) {
			Fail(c, ResourceNotFound)
		}
	})
	private := r.Group(businessPrefix, b.authenticate)
	private.GET("/households/current", b.currentHousehold)
	private.GET("/households", b.listHouseholds)
	private.POST("/households", b.createHousehold)
	homes := private.Group("/households/:household_id")
	private.POST("/images", b.issueImage)
	private.PUT("/images/:id/completion", b.completeImage)
	private.POST("/invites/join", b.joinInvite)
	private.POST("/invites/preview", b.previewInvite)
	homes.POST("/invites", b.inHousehold(createInvite))
	homes.PUT("/selection", b.inHousehold(selectHousehold))
	homes.GET("", b.inHousehold(readHousehold))
	homes.GET("/members", b.inHousehold(listMembers))
	homes.GET("/members/:user_id", b.inHousehold(readMember))
	private.GET("/session", func(c *gin.Context) { OK(c, "成功", gin.H{"user_id": c.GetString("user_id")}) })
	r.POST(businessPrefix+"/sessions", b.login)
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
