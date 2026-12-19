package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"livepoll/internal/models"
)

type HealthPinger func(ctx context.Context) error

type HealthHandler struct {
	pingMongo HealthPinger
	pingRedis HealthPinger
	logger    *slog.Logger
}

func NewHealthHandler(pingMongo, pingRedis HealthPinger, logger *slog.Logger) *HealthHandler {
	return &HealthHandler{
		pingMongo: pingMongo,
		pingRedis: pingRedis,
		logger:    logger,
	}
}

func (h *HealthHandler) Check(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	status := map[string]string{
		"mongo": "ok",
		"redis": "ok",
	}
	failed := make(map[string]string)

	if err := h.pingMongo(ctx); err != nil {
		h.logger.Error("health_mongo_failed", "error", err)
		status["mongo"] = "unavailable"
		failed["mongo"] = "unavailable"
	}
	if err := h.pingRedis(ctx); err != nil {
		h.logger.Error("health_redis_failed", "error", err)
		status["redis"] = "unavailable"
		failed["redis"] = "unavailable"
	}

	if len(failed) > 0 {
		models.WriteErrorWithFields(
			c,
			http.StatusServiceUnavailable,
			"service_unavailable",
			"One or more backing services are unavailable.",
			failed,
		)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"services": status,
	})
}
