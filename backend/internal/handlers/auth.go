package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/middleware"
	"livepoll/internal/models"
	"livepoll/internal/services"
	"livepoll/internal/validation"
)

type AuthServicer interface {
	Signup(ctx context.Context, email, password string) (*services.AuthResult, error)
	Login(ctx context.Context, email, password string) (*services.AuthResult, error)
	GetUserByID(ctx context.Context, userID primitive.ObjectID) (*models.User, error)
}

type AuthHandler struct {
	auth   AuthServicer
	logger *slog.Logger
}

func NewAuthHandler(auth AuthServicer, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		auth:   auth,
		logger: logger,
	}
}

type authRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Signup(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		models.WriteError(c, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
		return
	}

	if fields := validation.ValidateSignup(req.Email, req.Password); len(fields) > 0 {
		models.WriteValidationError(c, "Please fix the validation errors.", fields)
		return
	}

	result, err := h.auth.Signup(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, services.ErrEmailExists) {
			models.WriteError(c, http.StatusConflict, "email_exists", "An account with this email already exists.")
			return
		}
		h.logger.Error("signup_failed", "error", err)
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not create account.")
		return
	}

	c.JSON(http.StatusCreated, result)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		models.WriteError(c, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
		return
	}

	if fields := validation.ValidateLogin(req.Email, req.Password); len(fields) > 0 {
		models.WriteValidationError(c, "Please fix the validation errors.", fields)
		return
	}

	result, err := h.auth.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, services.ErrInvalidCredentials) {
			models.WriteError(c, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password.")
			return
		}
		h.logger.Error("login_failed", "error", err)
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not sign in.")
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	user, err := h.auth.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			models.WriteError(c, http.StatusUnauthorized, "unauthorized", "User account no longer exists.")
			return
		}
		h.logger.Error("me_failed", "error", err)
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not load account.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user})
}
