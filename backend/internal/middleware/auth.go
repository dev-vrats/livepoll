package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
)

const userIDContextKey = "userID"

type TokenParser func(token string) (primitive.ObjectID, error)

func RequireAuth(parseToken TokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if authHeader == "" {
			models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authorization header is required.")
			c.Abort()
			return
		}

		tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
		tokenString = strings.TrimSpace(tokenString)
		if !ok || tokenString == "" {
			models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authorization header must use Bearer token.")
			c.Abort()
			return
		}

		userID, err := parseToken(tokenString)
		if err != nil {
			models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Invalid or expired token.")
			c.Abort()
			return
		}

		c.Set(userIDContextKey, userID)
		c.Next()
	}
}

func UserIDFromContext(c *gin.Context) (primitive.ObjectID, bool) {
	raw, exists := c.Get(userIDContextKey)
	if !exists {
		return primitive.NilObjectID, false
	}
	id, ok := raw.(primitive.ObjectID)
	return id, ok
}
