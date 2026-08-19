package middleware

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"net/http"
	"strings"
)

const ActorKey = "actor_id"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = fmt.Sprintf("req-%d", nextID())
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

var idCounter int64

func nextID() int64 { idCounter++; return idCounter }
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Content-Security-Policy", "default-src 'self'")
		c.Header("Access-Control-Allow-Origin", "*")
		c.Next()
	}
}

// AuditNoStore prevents sensitive audit projections from being cached by clients.
func AuditNoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/v1/audits") {
			c.Header("Cache-Control", "no-store")
			c.Header("Pragma", "no-cache")
		}
		c.Next()
	}
}
func Recovery(log *zap.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, err any) {
		if log != nil {
			log.Error("panic recovered", zap.Any("error", err))
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL", "message": "internal server error", "request_id": c.GetString("request_id")})
	})
}
func Actor() gin.HandlerFunc {
	return func(c *gin.Context) {
		actor := c.GetHeader("X-User-ID")
		if actor == "" {
			actor = "anonymous"
		}
		c.Set(ActorKey, actor)
		c.Next()
	}
}
func GetActor(c *gin.Context) string {
	v, _ := c.Get(ActorKey)
	if s, ok := v.(string); ok {
		return s
	}
	return "anonymous"
}
