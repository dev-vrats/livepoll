package services

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/repository"
)

var (
	ErrPollClosed    = errors.New("poll is closed")
	ErrInvalidOption = errors.New("invalid option")
	ErrAlreadyVoted  = errors.New("already voted")
)

type VoteService struct {
	polls     repository.PollRepository
	votes     repository.VoteRepository
	counts    repository.CountsRepository
	pollState *PollService
	logger    *slog.Logger
	now       func() time.Time
}

func NewVoteService(
	polls repository.PollRepository,
	votes repository.VoteRepository,
	counts repository.CountsRepository,
	pollState *PollService,
	logger *slog.Logger,
) *VoteService {
	return &VoteService{
		polls:     polls,
		votes:     votes,
		counts:    counts,
		pollState: pollState,
		logger:    logger,
		now:       func() time.Time { return time.Now().UTC() },
	}
}

func (s *VoteService) Vote(
	ctx context.Context,
	pollID primitive.ObjectID,
	optionID string,
	voterKey string,
) (*models.PollView, error) {
	poll, err := s.polls.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, err
	}

	now := s.now()
	if poll.EffectiveStatus(now) == models.PollStatusClosed {
		return nil, ErrPollClosed
	}

	if !pollHasOption(poll, optionID) {
		return nil, ErrInvalidOption
	}

	// Step 1: Durable write in MongoDB. The unique (pollId, voterKey) index prevents double votes.
	vote := &models.Vote{
		ID:        primitive.NewObjectID(),
		PollID:    pollID,
		OptionID:  optionID,
		VoterKey:  voterKey,
		CreatedAt: now,
	}
	if err := s.votes.Insert(ctx, vote); err != nil {
		if errors.Is(err, repository.ErrDuplicateVote) {
			return nil, ErrAlreadyVoted
		}
		return nil, err
	}

	// Step 2: Update live counts in Redis (rebuilding from MongoDB if the hash was missing).
	counts := s.syncCountsAfterVote(ctx, poll, optionID)
	view := models.NewPollView(poll, counts, now)

	// Step 3: Publish updated results to Redis pub/sub for all connected SSE listeners.
	if payload, err := json.Marshal(view); err == nil {
		if pubErr := s.counts.PublishUpdate(ctx, pollID.Hex(), payload); pubErr != nil {
			s.logger.Error("publish_vote_update_failed", "error", pubErr, "poll_id", pollID.Hex())
		}
	}

	return view, nil
}

func (s *VoteService) syncCountsAfterVote(ctx context.Context, poll *models.Poll, optionID string) map[string]int64 {
	pollID := poll.ID.Hex()

	existing, exists, err := s.counts.GetAll(ctx, pollID)
	if err != nil {
		s.logger.Error("redis_read_after_vote_failed", "error", err, "poll_id", pollID)
		return s.fallbackMongoCounts(ctx, poll)
	}

	if !exists {
		// Vote is already inserted in MongoDB, so rebuilding naturally includes it once.
		rebuilt, rebuildErr := s.pollState.RebuildCounts(ctx, poll)
		if rebuildErr != nil {
			s.logger.Error("redis_rebuild_after_vote_failed", "error", rebuildErr, "poll_id", pollID)
			return s.fallbackMongoCounts(ctx, poll)
		}
		return rebuilt
	}

	newVal, incErr := s.counts.Increment(ctx, pollID, optionID)
	if incErr != nil {
		s.logger.Error("redis_hincrby_failed", "error", incErr, "poll_id", pollID)
		// Clear the potentially stale key so the next read rebuilds cleanly from MongoDB.
		_ = s.counts.DeletePollKeys(ctx, pollID)
		return s.fallbackMongoCounts(ctx, poll)
	}

	complete := fillMissingOptions(poll.Options, existing)
	complete[optionID] = newVal
	return complete
}

func (s *VoteService) fallbackMongoCounts(ctx context.Context, poll *models.Poll) map[string]int64 {
	agg, err := s.votes.CountByPoll(ctx, poll.ID)
	if err != nil {
		s.logger.Error("mongo_fallback_counts_failed", "error", err, "poll_id", poll.ID.Hex())
		return fillMissingOptions(poll.Options, nil)
	}
	return fillMissingOptions(poll.Options, agg)
}

func pollHasOption(poll *models.Poll, optionID string) bool {
	for _, opt := range poll.Options {
		if opt.ID == optionID {
			return true
		}
	}
	return false
}
