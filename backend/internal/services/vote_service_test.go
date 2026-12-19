package services

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"livepoll/internal/models"
	"livepoll/internal/repository"
)

type fakePollRepo struct {
	polls map[primitive.ObjectID]*models.Poll
}

func (f *fakePollRepo) EnsureIndexes(context.Context) error { return nil }
func (f *fakePollRepo) Create(_ context.Context, p *models.Poll) error {
	f.polls[p.ID] = p
	return nil
}
func (f *fakePollRepo) FindByID(_ context.Context, id primitive.ObjectID) (*models.Poll, error) {
	p, ok := f.polls[id]
	if !ok {
		return nil, repository.ErrPollNotFound
	}
	return p, nil
}
func (f *fakePollRepo) ListByOwner(_ context.Context, ownerID primitive.ObjectID) ([]*models.Poll, error) {
	var out []*models.Poll
	for _, p := range f.polls {
		if p.OwnerID == ownerID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *fakePollRepo) Close(_ context.Context, id primitive.ObjectID) (*models.Poll, error) {
	p, ok := f.polls[id]
	if !ok {
		return nil, repository.ErrPollNotFound
	}
	p.Status = models.PollStatusClosed
	return p, nil
}
func (f *fakePollRepo) Delete(_ context.Context, id primitive.ObjectID) error {
	delete(f.polls, id)
	return nil
}

type fakeVoteRepo struct {
	votes []*models.Vote
	seen  map[string]bool
}

func newFakeVoteRepo() *fakeVoteRepo {
	return &fakeVoteRepo{seen: make(map[string]bool)}
}

func (f *fakeVoteRepo) EnsureIndexes(context.Context) error { return nil }
func (f *fakeVoteRepo) Insert(_ context.Context, v *models.Vote) error {
	key := v.PollID.Hex() + ":" + v.VoterKey
	if f.seen[key] {
		return repository.ErrDuplicateVote
	}
	f.seen[key] = true
	f.votes = append(f.votes, v)
	return nil
}
func (f *fakeVoteRepo) CountByPoll(_ context.Context, pollID primitive.ObjectID) (map[string]int64, error) {
	counts := make(map[string]int64)
	for _, v := range f.votes {
		if v.PollID == pollID {
			counts[v.OptionID]++
		}
	}
	return counts, nil
}
func (f *fakeVoteRepo) DeleteByPoll(_ context.Context, pollID primitive.ObjectID) error {
	var kept []*models.Vote
	for _, v := range f.votes {
		if v.PollID != pollID {
			kept = append(kept, v)
		}
	}
	f.votes = kept
	return nil
}

type fakeCountsRepo struct {
	hashes      map[string]map[string]int64
	locked      map[string]bool
	published   [][]byte
	deletedKeys []string
	incErr      error
	pubErr      error
}

func newFakeCountsRepo() *fakeCountsRepo {
	return &fakeCountsRepo{
		hashes: make(map[string]map[string]int64),
		locked: make(map[string]bool),
	}
}

func (f *fakeCountsRepo) GetAll(_ context.Context, pollID string) (map[string]int64, bool, error) {
	h, ok := f.hashes[pollID]
	if !ok || len(h) == 0 {
		return nil, false, nil
	}
	copyMap := make(map[string]int64, len(h))
	for k, v := range h {
		copyMap[k] = v
	}
	return copyMap, true, nil
}
func (f *fakeCountsRepo) SetAll(_ context.Context, pollID string, counts map[string]int64) error {
	copyMap := make(map[string]int64, len(counts))
	for k, v := range counts {
		copyMap[k] = v
	}
	f.hashes[pollID] = copyMap
	return nil
}
func (f *fakeCountsRepo) Increment(_ context.Context, pollID, optionID string) (int64, error) {
	if f.incErr != nil {
		return 0, f.incErr
	}
	if f.hashes[pollID] == nil {
		f.hashes[pollID] = make(map[string]int64)
	}
	f.hashes[pollID][optionID]++
	return f.hashes[pollID][optionID], nil
}
func (f *fakeCountsRepo) AcquireRebuildLock(_ context.Context, pollID string, _ time.Duration) (bool, error) {
	if f.locked[pollID] {
		return false, nil
	}
	f.locked[pollID] = true
	return true, nil
}
func (f *fakeCountsRepo) ReleaseRebuildLock(_ context.Context, pollID string) error {
	delete(f.locked, pollID)
	return nil
}
func (f *fakeCountsRepo) PublishUpdate(_ context.Context, _ string, payload []byte) error {
	if f.pubErr != nil {
		return f.pubErr
	}
	f.published = append(f.published, payload)
	return nil
}
func (f *fakeCountsRepo) DeletePollKeys(_ context.Context, pollID string) error {
	delete(f.hashes, pollID)
	f.deletedKeys = append(f.deletedKeys, pollID)
	return nil
}

func newTestVoteSetup() (*models.Poll, *fakePollRepo, *fakeVoteRepo, *fakeCountsRepo, *VoteService) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pollID := primitive.NewObjectID()
	poll := &models.Poll{
		ID:      pollID,
		OwnerID: primitive.NewObjectID(),
		Title:   "Lunch choice?",
		Status:  models.PollStatusOpen,
		Options: []models.PollOption{
			{ID: "opt_1", Text: "Tacos"},
			{ID: "opt_2", Text: "Ramen"},
		},
		CreatedAt: time.Now().UTC(),
	}

	pollRepo := &fakePollRepo{polls: map[primitive.ObjectID]*models.Poll{pollID: poll}}
	voteRepo := newFakeVoteRepo()
	countsRepo := newFakeCountsRepo()
	countsRepo.hashes[pollID.Hex()] = map[string]int64{"opt_1": 0, "opt_2": 0}

	pollSvc := NewPollService(pollRepo, voteRepo, countsRepo, logger)
	voteSvc := NewVoteService(pollRepo, voteRepo, countsRepo, pollSvc, logger)
	return poll, pollRepo, voteRepo, countsRepo, voteSvc
}

func TestVoteService_DuplicateVote(t *testing.T) {
	poll, _, _, countsRepo, svc := newTestVoteSetup()

	view, err := svc.Vote(context.Background(), poll.ID, "opt_1", "voter-abc")
	if err != nil {
		t.Fatalf("first vote failed: %v", err)
	}
	if view.TotalVotes != 1 || len(countsRepo.published) != 1 {
		t.Fatalf("expected 1 vote and 1 publish, got total=%d pubs=%d", view.TotalVotes, len(countsRepo.published))
	}

	_, err = svc.Vote(context.Background(), poll.ID, "opt_2", "voter-abc")
	if !errors.Is(err, ErrAlreadyVoted) {
		t.Fatalf("expected ErrAlreadyVoted, got %v", err)
	}
	if len(countsRepo.published) != 1 {
		t.Fatalf("duplicate vote must not publish update, got %d publishes", len(countsRepo.published))
	}
}

func TestVoteService_ClosedPoll(t *testing.T) {
	poll, _, voteRepo, _, svc := newTestVoteSetup()
	poll.Status = models.PollStatusClosed

	_, err := svc.Vote(context.Background(), poll.ID, "opt_1", "voter-1")
	if !errors.Is(err, ErrPollClosed) {
		t.Fatalf("expected ErrPollClosed, got %v", err)
	}
	if len(voteRepo.votes) != 0 {
		t.Fatal("closed poll must not insert votes")
	}
}

func TestVoteService_RebuildsMissingRedisHash(t *testing.T) {
	poll, _, voteRepo, countsRepo, svc := newTestVoteSetup()

	// Seed an existing vote in MongoDB and wipe Redis to simulate restart/eviction.
	_ = voteRepo.Insert(context.Background(), &models.Vote{
		ID:       primitive.NewObjectID(),
		PollID:   poll.ID,
		OptionID: "opt_1",
		VoterKey: "existing-voter",
	})
	delete(countsRepo.hashes, poll.ID.Hex())

	view, err := svc.Vote(context.Background(), poll.ID, "opt_1", "new-voter")
	if err != nil {
		t.Fatalf("vote after redis wipe failed: %v", err)
	}
	if view.TotalVotes != 2 {
		t.Fatalf("expected totalVotes=2 after rebuild, got %d", view.TotalVotes)
	}
	// Zero-vote option opt_2 must still be stored in Redis hash.
	rebuilt := countsRepo.hashes[poll.ID.Hex()]
	if val, ok := rebuilt["opt_2"]; !ok || val != 0 {
		t.Fatalf("expected opt_2=0 in rebuilt hash, got %v", rebuilt)
	}
	if rebuilt["opt_1"] != 2 {
		t.Fatalf("expected opt_1=2 in rebuilt hash, got %v", rebuilt)
	}
	if countsRepo.locked[poll.ID.Hex()] {
		t.Fatal("rebuild lock should be released")
	}
}

func TestVoteService_RedisFailureAfterInsert(t *testing.T) {
	poll, _, voteRepo, countsRepo, svc := newTestVoteSetup()
	countsRepo.incErr = errors.New("redis down")

	view, err := svc.Vote(context.Background(), poll.ID, "opt_2", "voter-99")
	if err != nil {
		t.Fatalf("vote should still succeed when redis fails after mongo insert: %v", err)
	}
	if len(voteRepo.votes) != 1 {
		t.Fatalf("expected vote persisted in mongo, got %d", len(voteRepo.votes))
	}
	if view.TotalVotes != 1 || view.Options[1].Count != 1 {
		t.Fatalf("expected fallback mongo counts to reflect vote, got %+v", view)
	}
	if len(countsRepo.deletedKeys) != 1 {
		t.Fatal("expected stale redis key to be deleted for clean rebuild on next read")
	}
}
