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

var ErrPollNotFound = errors.New("poll not found")

type PollRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, poll *models.Poll) error
	FindByID(ctx context.Context, id primitive.ObjectID) (*models.Poll, error)
	ListByOwner(ctx context.Context, ownerID primitive.ObjectID) ([]*models.Poll, error)
	Close(ctx context.Context, id primitive.ObjectID) (*models.Poll, error)
	Delete(ctx context.Context, id primitive.ObjectID) error
}

type MongoPollRepo struct {
	col *mongo.Collection
}

func NewMongoPollRepo(db *mongo.Database) *MongoPollRepo {
	return &MongoPollRepo{
		col: db.Collection("polls"),
	}
}

func (r *MongoPollRepo) EnsureIndexes(ctx context.Context) error {
	model := mongo.IndexModel{
		Keys:    bson.D{{Key: "ownerId", Value: 1}, {Key: "createdAt", Value: -1}},
		Options: options.Index().SetName("owner_created_idx"),
	}
	if _, err := r.col.Indexes().CreateOne(ctx, model); err != nil {
		return fmt.Errorf("create polls owner index: %w", err)
	}
	return nil
}

func (r *MongoPollRepo) Create(ctx context.Context, poll *models.Poll) error {
	if _, err := r.col.InsertOne(ctx, poll); err != nil {
		return fmt.Errorf("insert poll: %w", err)
	}
	return nil
}

func (r *MongoPollRepo) FindByID(ctx context.Context, id primitive.ObjectID) (*models.Poll, error) {
	var poll models.Poll
	err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&poll)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("find poll by id: %w", err)
	}
	return &poll, nil
}

func (r *MongoPollRepo) ListByOwner(ctx context.Context, ownerID primitive.ObjectID) ([]*models.Poll, error) {
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}})
	cursor, err := r.col.Find(ctx, bson.M{"ownerId": ownerID}, opts)
	if err != nil {
		return nil, fmt.Errorf("list polls by owner: %w", err)
	}
	defer cursor.Close(ctx)

	polls := make([]*models.Poll, 0)
	if err := cursor.All(ctx, &polls); err != nil {
		return nil, fmt.Errorf("decode polls: %w", err)
	}
	return polls, nil
}

func (r *MongoPollRepo) Close(ctx context.Context, id primitive.ObjectID) (*models.Poll, error) {
	var updated models.Poll
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	err := r.col.FindOneAndUpdate(
		ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": models.PollStatusClosed}},
		opts,
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("close poll: %w", err)
	}
	return &updated, nil
}

func (r *MongoPollRepo) Delete(ctx context.Context, id primitive.ObjectID) error {
	res, err := r.col.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return fmt.Errorf("delete poll: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrPollNotFound
	}
	return nil
}
