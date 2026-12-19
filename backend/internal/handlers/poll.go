package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/middleware"
	"livepoll/internal/models"
	"livepoll/internal/services"
	"livepoll/internal/validation"
)

type PollServicer interface {
	Create(ctx context.Context, ownerID primitive.ObjectID, title string, optionTexts []string, closesAt *time.Time) (*models.PollView, error)
	GetByID(ctx context.Context, pollID primitive.ObjectID) (*models.PollView, error)
	ListMine(ctx context.Context, ownerID primitive.ObjectID) ([]*models.PollView, error)
	Close(ctx context.Context, pollID, requesterID primitive.ObjectID) (*models.PollView, error)
	Delete(ctx context.Context, pollID, requesterID primitive.ObjectID) error
}

type PollHandler struct {
	polls  PollServicer
	voters *services.VoterIdentity
	logger *slog.Logger
}

func NewPollHandler(polls PollServicer, voters *services.VoterIdentity, logger *slog.Logger) *PollHandler {
	return &PollHandler{
		polls:  polls,
		voters: voters,
		logger: logger,
	}
}

type createPollRequest struct {
	Title    string   `json:"title"`
	Options  []string `json:"options"`
	ClosesAt *string  `json:"closesAt"`
}

func (h *PollHandler) Create(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	var req createPollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		models.WriteError(c, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
		return
	}

	var closesAt *time.Time
	if req.ClosesAt != nil && *req.ClosesAt != "" {
		parsed, err := time.Parse(time.RFC3339, *req.ClosesAt)
		if err != nil {
			models.WriteValidationError(c, "Please fix the validation errors.", map[string]string{
				"closesAt": "Closing time must be a valid RFC3339 timestamp.",
			})
			return
		}
		utc := parsed.UTC()
		closesAt = &utc
	}

	cleanTitle, cleanOptions, fields := validation.ValidateCreatePoll(req.Title, req.Options, closesAt, time.Now().UTC())
	if len(fields) > 0 {
		models.WriteValidationError(c, "Please fix the validation errors.", fields)
		return
	}

	poll, err := h.polls.Create(c.Request.Context(), userID, cleanTitle, cleanOptions, closesAt)
	if err != nil {
		h.logger.Error("create_poll_failed", "error", err)
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not create poll.")
		return
	}

	c.JSON(http.StatusCreated, gin.H{"poll": poll})
}

func (h *PollHandler) ListMine(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	polls, err := h.polls.ListMine(c.Request.Context(), userID)
	if err != nil {
		h.logger.Error("list_my_polls_failed", "error", err)
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not load your polls.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"polls": polls})
}

func (h *PollHandler) GetByID(c *gin.Context) {
	pollID, ok := validation.ParseObjectID(c.Param("id"))
	if !ok {
		models.WriteValidationError(c, "Invalid poll ID.", map[string]string{
			"id": "Poll ID must be a valid 24-character hex ObjectID.",
		})
		return
	}

	poll, err := h.polls.GetByID(c.Request.Context(), pollID)
	if err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
			return
		}
		h.logger.Error("get_poll_failed", "error", err, "poll_id", pollID.Hex())
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not load poll.")
		return
	}

	// Issue the signed HttpOnly voter cookie on first visit to a poll.
	h.voters.EnsureCookie(c.Writer, c.Request)
	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

func (h *PollHandler) Close(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	pollID, ok := validation.ParseObjectID(c.Param("id"))
	if !ok {
		models.WriteValidationError(c, "Invalid poll ID.", map[string]string{
			"id": "Poll ID must be a valid 24-character hex ObjectID.",
		})
		return
	}

	poll, err := h.polls.Close(c.Request.Context(), pollID, userID)
	if err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
			return
		}
		if errors.Is(err, services.ErrForbidden) {
			models.WriteError(c, http.StatusForbidden, "forbidden", "Only the poll owner can close this poll.")
			return
		}
		h.logger.Error("close_poll_failed", "error", err, "poll_id", pollID.Hex())
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not close poll.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

func (h *PollHandler) Delete(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		models.WriteError(c, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}

	pollID, ok := validation.ParseObjectID(c.Param("id"))
	if !ok {
		models.WriteValidationError(c, "Invalid poll ID.", map[string]string{
			"id": "Poll ID must be a valid 24-character hex ObjectID.",
		})
		return
	}

	err := h.polls.Delete(c.Request.Context(), pollID, userID)
	if err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
			return
		}
		if errors.Is(err, services.ErrForbidden) {
			models.WriteError(c, http.StatusForbidden, "forbidden", "Only the poll owner can delete this poll.")
			return
		}
		h.logger.Error("delete_poll_failed", "error", err, "poll_id", pollID.Hex())
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not delete poll.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"deleted": true})
}
