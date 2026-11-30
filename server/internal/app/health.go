package app

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func registerHealth(router *gin.Engine, db *sql.DB, redisClient *redis.Client) {
	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/health/ready", func(c *gin.Context) {
		status := readiness(c.Request.Context(), db, redisClient)
		code := http.StatusOK
		if status["status"] != "ok" {
			code = http.StatusServiceUnavailable
		}
		c.JSON(code, status)
	})
}

func readiness(ctx context.Context, db *sql.DB, redisClient *redis.Client) gin.H {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if db == nil || db.PingContext(ctx) != nil {
		return gin.H{"status": "unavailable", "postgres": false}
	}
	if redisClient.Ping(ctx).Err() != nil {
		return gin.H{"status": "unavailable", "postgres": true, "redis": false}
	}
	return gin.H{"status": "ok", "postgres": true, "redis": true}
}
