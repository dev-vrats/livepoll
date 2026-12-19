package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"livepoll/internal/models"
)

func RateLimit(client *redis.Client, logger *slog.Logger, bucket string, limit int64, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := fmt.Sprintf("ratelimit:%s:%s", bucket, c.ClientIP())
		ctx := c.Request.Context()

		count, err := client.Incr(ctx, key).Result()
		if err != nil {
			// Fail open on brief Redis errors so users aren't locked out of voting or login.
			logger.Error("rate_limit_redis_failed", "error", err, "bucket", bucket)
			c.Next()
			return
		}

		if count == 1 {
			if err := client.Expire(ctx, key, window).Err(); err != nil {
				logger.Error("rate_limit_expire_failed", "error", err, "bucket", bucket)
			}
		} else if ttl, ttlErr := client.TTL(ctx, key).Result(); ttlErr == nil && ttl < 0 {
			// Recover if the process crashed between INCR and EXPIRE.
			_ = client.Expire(ctx, key, window).Err()
		}

		if count > limit {
			retryAfter := int(window.Seconds())
			if ttl, ttlErr := client.TTL(ctx, key).Result(); ttlErr == nil && ttl > 0 {
				retryAfter = int(ttl.Seconds()) + 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			models.WriteError(c, http.StatusTooManyRequests, "rate_limited", "Too many requests. Please wait a minute and try again.")
			c.Abort()
			return
		}

		c.Next()
	}
}
