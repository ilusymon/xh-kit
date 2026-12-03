package api

import "github.com/gin-gonic/gin"

const userKey = "user_id"

func SetUserID(c *gin.Context, id string) { c.Set(userKey, id) }
func UserID(c *gin.Context) string        { return c.GetString(userKey) }
