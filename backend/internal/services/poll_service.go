package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/repository"
)

const (
	rebuildLockTTL  = 5 * time.Second
	rebuildRetries  = 3
	rebuildWaitStep = 50 * time.Millisecond
)

var (
	ErrPollNotFound = errors.New("poll not found")
	ErrForbidden    = errors.New("forbidden")
)

type PollService struct {
	polls  repository.PollRepository
	votes  repository.VoteRepository
	counts repository.CountsRepository
	logger *slog.Logger
	now    func() time.Time
}

func NewPollService(
	polls repository.PollRepository,
	votes repository.VoteRepository,
	counts repository.CountsRepository,
	logger *slog.Logger,
) *PollService {
	return &PollService{
		polls:  polls,
		votes:  votes,
		counts: counts,
		logger: logger,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func (s *PollService) Create(
	ctx context.Context,
	ownerID primitive.ObjectID,
	title string,
	optionTexts []string,
	closesAt *time.Time,
) (*models.PollView, error) {
	options := make([]models.PollOption, len(optionTexts))
	zeroCounts := make(map[string]int64, len(optionTexts))
	for i, text := range optionTexts {
		id := fmt.Sprintf("opt_%d", i+1)
		options[i] = models.PollOption{
			ID:   id,
			Text: text,
		}
		zeroCounts[id] = 0
	}

	now := s.now()
	poll := &models.Poll{
		ID:        primitive.NewObjectID(),
		OwnerID:   ownerID,
		Title:     title,
		Options:   options,
		Status:    models.PollStatusOpen,
		CreatedAt: now,
		ClosesAt:  closesAt,
	}

	if err := s.polls.Create(ctx, poll); err != nil {
		return nil, err
	}

	if err := s.counts.SetAll(ctx, poll.ID.Hex(), zeroCounts); err != nil {
		// Next read rebuilds the hash from MongoDB if Redis was temporarily unreachable.
		s.logger.Error("init_counts_failed", "error", err, "poll_id", poll.ID.Hex())
	}

	return models.NewPollView(poll, zeroCounts, now), nil
}

func (s *PollService) GetByID(ctx context.Context, pollID primitive.ObjectID) (*models.PollView, error) {
	poll, err := s.polls.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, err
	}

	counts, err := s.GetCounts(ctx, poll)
	if err != nil {
		return nil, err
	}
	return models.NewPollView(poll, counts, s.now()), nil
}

func (s *PollService) ListMine(ctx context.Context, ownerID primitive.ObjectID) ([]*models.PollView, error) {
	polls, err := s.polls.ListByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	now := s.now()
	views := make([]*models.PollView, len(polls))
	for i, poll := range polls {
		counts, err := s.GetCounts(ctx, poll)
		if err != nil {
			return nil, err
		}
		views[i] = models.NewPollView(poll, counts, now)
	}
	return views, nil
}

func (s *PollService) Close(ctx context.Context, pollID, requesterID primitive.ObjectID) (*models.PollView, error) {
	poll, err := s.polls.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, err
	}

	if poll.OwnerID != requesterID {
		return nil, ErrForbidden
	}

	updated, err := s.polls.Close(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, err
	}

	counts, err := s.GetCounts(ctx, updated)
	if err != nil {
		return nil, err
	}
	view := models.NewPollView(updated, counts, s.now())

	if payload, err := json.Marshal(view); err == nil {
		if pubErr := s.counts.PublishUpdate(ctx, updated.ID.Hex(), payload); pubErr != nil {
			s.logger.Error("publish_close_failed", "error", pubErr, "poll_id", updated.ID.Hex())
		}
	}

	return view, nil
}

func (s *PollService) Delete(ctx context.Context, pollID, requesterID primitive.ObjectID) error {
	poll, err := s.polls.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return ErrPollNotFound
		}
		return err
	}

	if poll.OwnerID != requesterID {
		return ErrForbidden
	}

	if err := s.polls.Delete(ctx, pollID); err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return ErrPollNotFound
		}
		return err
	}

	if err := s.votes.DeleteByPoll(ctx, pollID); err != nil {
		s.logger.Error("delete_poll_votes_failed", "error", err, "poll_id", pollID.Hex())
	}
	if err := s.counts.DeletePollKeys(ctx, pollID.Hex()); err != nil {
		s.logger.Error("delete_poll_redis_keys_failed", "error", err, "poll_id", pollID.Hex())
	}
	return nil
}

// GetCounts reads live counts from Redis and rebuilds from MongoDB on a cache miss,
// guarded by a short SET NX lock so concurrent misses do not trigger a stampede.
func (s *PollService) GetCounts(ctx context.Context, poll *models.Poll) (map[string]int64, error) {
	pollID := poll.ID.Hex()
	counts, exists, err := s.counts.GetAll(ctx, pollID)
	if err == nil && exists {
		return fillMissingOptions(poll.Options, counts), nil
	}
	if err != nil {
		s.logger.Error("redis_get_counts_failed", "error", err, "poll_id", pollID)
		agg, aggErr := s.votes.CountByPoll(ctx, poll.ID)
		if aggErr != nil {
			return nil, aggErr
		}
		return fillMissingOptions(poll.Options, agg), nil
	}

	return s.RebuildCounts(ctx, poll)
}

func (s *PollService) RebuildCounts(ctx context.Context, poll *models.Poll) (map[string]int64, error) {
	pollID := poll.ID.Hex()

	locked, lockErr := s.counts.AcquireRebuildLock(ctx, pollID, rebuildLockTTL)
	if lockErr != nil {
		s.logger.Error("rebuild_lock_failed", "error", lockErr, "poll_id", pollID)
	}

	if locked {
		defer func() {
			if err := s.counts.ReleaseRebuildLock(context.Background(), pollID); err != nil {
				s.logger.Error("rebuild_unlock_failed", "error", err, "poll_id", pollID)
			}
		}()

		return s.aggregateAndStore(ctx, poll)
	}

	// Another request holds the rebuild lock; wait briefly and re-read Redis.
	for i := 0; i < rebuildRetries; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(rebuildWaitStep):
		}

		counts, exists, err := s.counts.GetAll(ctx, pollID)
		if err == nil && exists {
			return fillMissingOptions(poll.Options, counts), nil
		}
	}

	// Fallback if the lock holder failed or timed out.
	agg, err := s.votes.CountByPoll(ctx, poll.ID)
	if err != nil {
		return nil, err
	}
	return fillMissingOptions(poll.Options, agg), nil
}

func (s *PollService) aggregateAndStore(ctx context.Context, poll *models.Poll) (map[string]int64, error) {
	agg, err := s.votes.CountByPoll(ctx, poll.ID)
	if err != nil {
		return nil, err
	}
	complete := fillMissingOptions(poll.Options, agg)

	if err := s.counts.SetAll(ctx, poll.ID.Hex(), complete); err != nil {
		s.logger.Error("rebuild_set_counts_failed", "error", err, "poll_id", poll.ID.Hex())
	}
	return complete, nil
}

func fillMissingOptions(options []models.PollOption, counts map[string]int64) map[string]int64 {
	complete := make(map[string]int64, len(options))
	for _, opt := range options {
		complete[opt.ID] = counts[opt.ID]
	}
	return complete
}
