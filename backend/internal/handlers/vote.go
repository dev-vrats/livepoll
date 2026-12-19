package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/services"
	"livepoll/internal/validation"
)

const sseHeartbeatInterval = 15 * time.Second

type VoteServicer interface {
	Vote(ctx context.Context, pollID primitive.ObjectID, optionID, voterKey string) (*models.PollView, error)
}

type VoteHandler struct {
	votes  VoteServicer
	polls  PollServicer
	voters *services.VoterIdentity
	hub    *services.Hub
	logger *slog.Logger
}

func NewVoteHandler(
	votes VoteServicer,
	polls PollServicer,
	voters *services.VoterIdentity,
	hub *services.Hub,
	logger *slog.Logger,
) *VoteHandler {
	return &VoteHandler{
		votes:  votes,
		polls:  polls,
		voters: voters,
		hub:    hub,
		logger: logger,
	}
}

type voteRequest struct {
	OptionID string `json:"optionId"`
}

func (h *VoteHandler) Vote(c *gin.Context) {
	pollID, ok := validation.ParseObjectID(c.Param("id"))
	if !ok {
		models.WriteValidationError(c, "Invalid poll ID.", map[string]string{
			"id": "Poll ID must be a valid 24-character hex ObjectID.",
		})
		return
	}

	var req voteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		models.WriteError(c, http.StatusBadRequest, "invalid_json", "Request body must be valid JSON.")
		return
	}

	optionID := strings.TrimSpace(req.OptionID)
	if optionID == "" {
		models.WriteValidationError(c, "Please choose an option.", map[string]string{
			"optionId": "Option ID is required.",
		})
		return
	}

	voterKey := h.voters.Resolve(c.Writer, c.Request, c.ClientIP())
	poll, err := h.votes.Vote(c.Request.Context(), pollID, optionID, voterKey)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrPollNotFound):
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
		case errors.Is(err, services.ErrPollClosed):
			models.WriteError(c, http.StatusConflict, "poll_closed", "This poll is closed and no longer accepting votes.")
		case errors.Is(err, services.ErrAlreadyVoted):
			models.WriteError(c, http.StatusConflict, "already_voted", "You have already voted on this poll.")
		case errors.Is(err, services.ErrInvalidOption):
			models.WriteValidationError(c, "Invalid option.", map[string]string{
				"optionId": "Selected option does not exist in this poll.",
			})
		default:
			h.logger.Error("vote_failed", "error", err, "poll_id", pollID.Hex())
			models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not record vote.")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

func (h *VoteHandler) Stream(c *gin.Context) {
	pollID, ok := validation.ParseObjectID(c.Param("id"))
	if !ok {
		models.WriteValidationError(c, "Invalid poll ID.", map[string]string{
			"id": "Poll ID must be a valid 24-character hex ObjectID.",
		})
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		models.WriteError(c, http.StatusInternalServerError, "stream_unsupported", "Streaming is not supported by this server.")
		return
	}

	// Verify the poll exists before subscribing to Redis pub/sub.
	if _, err := h.polls.GetByID(c.Request.Context(), pollID); err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
			return
		}
		h.logger.Error("stream_poll_check_failed", "error", err, "poll_id", pollID.Hex())
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not open live stream.")
		return
	}

	// Subscribe first, then read the initial snapshot so updates during connect aren't missed.
	updatesCh, unsubscribe := h.hub.Subscribe(pollID.Hex())
	defer unsubscribe()

	initial, err := h.polls.GetByID(c.Request.Context(), pollID)
	if err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			models.WriteError(c, http.StatusNotFound, "poll_not_found", "Poll not found.")
			return
		}
		h.logger.Error("stream_initial_load_failed", "error", err, "poll_id", pollID.Hex())
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not load poll results.")
		return
	}

	initialJSON, err := json.Marshal(initial)
	if err != nil {
		models.WriteError(c, http.StatusInternalServerError, "internal_error", "Could not encode poll results.")
		return
	}

	headers := c.Writer.Header()
	headers.Set("Content-Type", "text/event-stream")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("Connection", "keep-alive")
	headers.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	if _, err := fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", initialJSON); err != nil {
		return
	}
	flusher.Flush()

	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()

	clientDone := c.Request.Context().Done()
	hubDone := h.hub.Done()

	for {
		select {
		case <-clientDone:
			return
		case <-hubDone:
			return
		case payload, open := <-updatesCh:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
