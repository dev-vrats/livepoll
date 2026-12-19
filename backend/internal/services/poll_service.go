package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/repository"
)

var (
	ErrPollNotFound = errors.New("poll not found")
	ErrForbidden    = errors.New("forbidden")
)

type PollService struct {
	polls repository.PollRepository
	now   func() time.Time
}

func NewPollService(polls repository.PollRepository) *PollService {
	return &PollService{
		polls: polls,
		now:   func() time.Time { return time.Now().UTC() },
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
	for i, text := range optionTexts {
		options[i] = models.PollOption{
			ID:   fmt.Sprintf("opt_%d", i+1),
			Text: text,
		}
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

	return models.NewPollView(poll, nil, now), nil
}

func (s *PollService) GetByID(ctx context.Context, pollID primitive.ObjectID) (*models.PollView, error) {
	poll, err := s.polls.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, err
	}

	return models.NewPollView(poll, nil, s.now()), nil
}

func (s *PollService) ListMine(ctx context.Context, ownerID primitive.ObjectID) ([]*models.PollView, error) {
	polls, err := s.polls.ListByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	now := s.now()
	views := make([]*models.PollView, len(polls))
	for i, poll := range polls {
		views[i] = models.NewPollView(poll, nil, now)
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

	return models.NewPollView(updated, nil, s.now()), nil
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
	return nil
}
