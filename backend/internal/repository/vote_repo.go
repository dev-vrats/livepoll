package repository

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"livepoll/internal/models"
)

var ErrDuplicateVote = errors.New("duplicate vote")

type VoteRepository interface {
	EnsureIndexes(ctx context.Context) error
	Insert(ctx context.Context, vote *models.Vote) error
	CountByPoll(ctx context.Context, pollID primitive.ObjectID) (map[string]int64, error)
	DeleteByPoll(ctx context.Context, pollID primitive.ObjectID) error
}

type MongoVoteRepo struct {
	col *mongo.Collection
}

func NewMongoVoteRepo(db *mongo.Database) *MongoVoteRepo {
	return &MongoVoteRepo{
		col: db.Collection("votes"),
	}
}

func (r *MongoVoteRepo) EnsureIndexes(ctx context.Context) error {
	model := mongo.IndexModel{
		Keys: bson.D{
			{Key: "pollId", Value: 1},
			{Key: "voterKey", Value: 1},
		},
		Options: options.Index().SetUnique(true).SetName("poll_voter_unique"),
	}
	if _, err := r.col.Indexes().CreateOne(ctx, model); err != nil {
		return fmt.Errorf("create votes unique index: %w", err)
	}
	return nil
}

func (r *MongoVoteRepo) Insert(ctx context.Context, vote *models.Vote) error {
	_, err := r.col.InsertOne(ctx, vote)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicateVote
		}
		return fmt.Errorf("insert vote: %w", err)
	}
	return nil
}

func (r *MongoVoteRepo) CountByPoll(ctx context.Context, pollID primitive.ObjectID) (map[string]int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"pollId": pollID}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$optionId",
			"count": bson.M{"$sum": 1},
		}}},
	}

	cursor, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("aggregate vote counts: %w", err)
	}
	defer cursor.Close(ctx)

	var rows []struct {
		OptionID string `bson:"_id"`
		Count    int64  `bson:"count"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("decode vote counts: %w", err)
	}

	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.OptionID] = row.Count
	}
	return counts, nil
}

func (r *MongoVoteRepo) DeleteByPoll(ctx context.Context, pollID primitive.ObjectID) error {
	if _, err := r.col.DeleteMany(ctx, bson.M{"pollId": pollID}); err != nil {
		return fmt.Errorf("delete votes for poll: %w", err)
	}
	return nil
}
