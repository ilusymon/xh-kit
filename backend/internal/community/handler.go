package community

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/apperr"
	"xh_kit/backend/internal/recipe"
)

type Handler struct {
	service   service
	validator api.Validator
}

func NewHandler(db *sqlx.DB, reader recipe.URLReader, v api.Validator) Handler {
	return Handler{service{db, reader}, v}
}

func (h Handler) Register(public, private *gin.RouterGroup) {
	public.GET("/notes", h.list)
	public.GET("/notes/:note_id", h.detail)
	public.GET("/notes/:note_id/comments", h.comments)
	private.POST("/households/:household_id/notes", h.publish)
	private.PUT("/notes/:note_id/like", h.reaction("note_like"))
	private.PUT("/notes/:note_id/favorite", h.reaction("note_favorite"))
	private.POST("/notes/:note_id/comments", h.addComment)
	private.PUT("/authors/:author_id/follow", h.follow)
	private.POST("/households/:household_id/notes/:note_id/imports", h.importRecipe)
	private.GET("/personal/note-stats", h.stats)
}

func respond(c *gin.Context, data any, err error, created string) {
	if errors.Is(err, sql.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	if err != nil {
		api.FailError(c, err)
		return
	}
	if created != "" {
		api.Created(c, created, data)
		return
	}
	api.OK(c, "成功", data)
}

func scope(f feedFilter) string {
	b, _ := json.Marshal(f)
	return fmt.Sprintf("notes-%x", sha256.Sum256(b))
}

func coordinate(c *gin.Context, key string, max float64) (float64, bool) {
	n, err := strconv.ParseFloat(c.Query(key), 64)
	if err != nil || math.IsNaN(n) || math.Abs(n) > max {
		api.FailError(c, invalid(key, "位置坐标无效"))
		return 0, false
	}
	return n, true
}

func (h Handler) list(c *gin.Context) {
	f := feedFilter{Feed: c.DefaultQuery("feed", "recommended"), Channel: c.Query("channel"), Query: strings.TrimSpace(c.Query("q")), User: api.UserID(c)}
	switch f.Feed {
	case "recommended":
	case "following", "mine", "favorites":
		if f.User == "" {
			api.Fail(c, api.Unauthenticated)
			return
		}
	case "nearby":
		var ok bool
		if f.Latitude, ok = coordinate(c, "latitude", 90); !ok {
			return
		}
		if f.Longitude, ok = coordinate(c, "longitude", 180); !ok {
			return
		}
	default:
		api.FailError(c, invalid("feed", "未知列表"))
		return
	}
	switch f.Channel {
	case "", "家常菜", "快手菜", "下饭", "主食", "汤羹":
	default:
		api.FailError(c, invalid("channel", "未知频道"))
		return
	}
	if utf8.RuneCountInString(f.Query) > 100 {
		api.FailError(c, invalid("q", "最多 100 字"))
		return
	}
	key := scope(f)
	limit, after, ok := api.PageBounds(c, key)
	if !ok {
		return
	}
	rows, err := h.service.list(c.Request.Context(), f, after, limit+1)
	respond(c, api.CursorPage(rows, limit, key, func(n note) string { return n.ID }), err, "")
}

func (h Handler) detail(c *gin.Context) {
	id, ok := api.PathID(c, "note_id", "笔记 ID 无效")
	if !ok {
		return
	}
	hid := c.Query("household_id")
	if hid != "" {
		if api.UserID(c) == "" {
			api.Fail(c, api.Unauthenticated)
			return
		}
		if !api.ValidID(hid) {
			api.FailError(c, invalid("household_id", "家庭 ID 无效"))
			return
		}
	}
	out, err := h.service.detail(c.Request.Context(), api.UserID(c), id, hid)
	respond(c, out, err, "")
}

func (h Handler) publish(c *gin.Context) {
	hid, ok := api.PathID(c, "household_id", "家庭 ID 无效")
	if !ok {
		return
	}
	var in publishInput
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	out, err := h.service.publish(c.Request.Context(), hid, api.UserID(c), in)
	respond(c, out, err, "已发布")
}

type targetState struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

func (h Handler) reaction(table string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := api.PathID(c, "note_id", "笔记 ID 无效")
		if !ok {
			return
		}
		var in targetState
		if !api.BindJSON(c, &in, h.validator) {
			return
		}
		out, err := h.service.react(c.Request.Context(), id, api.UserID(c), table, *in.Enabled)
		respond(c, out, err, "")
	}
}

func (h Handler) follow(c *gin.Context) {
	id, ok := api.PathID(c, "author_id", "作者 ID 无效")
	if !ok {
		return
	}
	var in targetState
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	on, err := h.service.follow(c.Request.Context(), api.UserID(c), id, *in.Enabled)
	respond(c, gin.H{"following": on}, err, "")
}

func (h Handler) comments(c *gin.Context) {
	id, ok := api.PathID(c, "note_id", "笔记 ID 无效")
	if !ok {
		return
	}
	key := "comments-" + id
	limit, after, ok := api.PageBounds(c, key)
	if !ok {
		return
	}
	rows, err := h.service.comments(c.Request.Context(), id, after, limit+1)
	respond(c, api.CursorPage(rows, limit, key, func(r comment) string { return r.ID }), err, "")
}

func (h Handler) addComment(c *gin.Context) {
	id, ok := api.PathID(c, "note_id", "笔记 ID 无效")
	if !ok {
		return
	}
	var in struct {
		RequestID string `json:"request_id" binding:"required"`
		Body      string `json:"body" binding:"required,max=1000"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	out, err := h.service.addComment(c.Request.Context(), id, api.UserID(c), in.Body, in.RequestID)
	respond(c, out, err, "已评论")
}

func (h Handler) importRecipe(c *gin.Context) {
	hid, ok := api.PathID(c, "household_id", "家庭 ID 无效")
	if !ok {
		return
	}
	id, ok := api.PathID(c, "note_id", "笔记 ID 无效")
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name" binding:"max=12"`
	}
	if !api.BindJSON(c, &in, h.validator) {
		return
	}
	out, err := h.service.importRecipe(c.Request.Context(), hid, api.UserID(c), id, strings.TrimSpace(in.Name))
	respond(c, out, err, "已保存")
}

func (h Handler) stats(c *gin.Context) {
	user := api.UserID(c)
	out, err := h.service.stats(c.Request.Context(), user)
	respond(c, out, err, "")
}
