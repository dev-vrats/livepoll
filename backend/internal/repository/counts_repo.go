package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func CountsKey(pollID string) string {
	return "poll:" + pollID + ":counts"
}

func RebuildLockKey(pollID string) string {
	return "poll:" + pollID + ":counts:lock"
}

func UpdatesChannel(pollID string) string {
	return "poll:" + pollID + ":updates"
}

type CountsRepository interface {
	GetAll(ctx context.Context, pollID string) (map[string]int64, bool, error)
	SetAll(ctx context.Context, pollID string, counts map[string]int64) error
	Increment(ctx context.Context, pollID, optionID string) (int64, error)
	AcquireRebuildLock(ctx context.Context, pollID string, ttl time.Duration) (bool, error)
	ReleaseRebuildLock(ctx context.Context, pollID string) error
	PublishUpdate(ctx context.Context, pollID string, payload []byte) error
	DeletePollKeys(ctx context.Context, pollID string) error
}

type RedisCountsRepo struct {
	client *redis.Client
}

func NewRedisCountsRepo(client *redis.Client) *RedisCountsRepo {
	return &RedisCountsRepo{client: client}
}

func (r *RedisCountsRepo) GetAll(ctx context.Context, pollID string) (map[string]int64, bool, error) {
	raw, err := r.client.HGetAll(ctx, CountsKey(pollID)).Result()
	if err != nil {
		return nil, false, fmt.Errorf("hgetall counts: %w", err)
	}
	if len(raw) == 0 {
		return nil, false, nil
	}

	counts := make(map[string]int64, len(raw))
	for optID, valStr := range raw {
		val, parseErr := strconv.ParseInt(valStr, 10, 64)
		if parseErr != nil {
			return nil, false, fmt.Errorf("parse count for %s: %w", optID, parseErr)
		}
		counts[optID] = val
	}
	return counts, true, nil
}

func (r *RedisCountsRepo) SetAll(ctx context.Context, pollID string, counts map[string]int64) error {
	if len(counts) == 0 {
		return nil
	}

	key := CountsKey(pollID)
	fields := make([]any, 0, len(counts)*2)
	for optID, val := range counts {
		fields = append(fields, optID, val)
	}

	pipe := r.client.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HSet(ctx, key, fields...)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("set all counts: %w", err)
	}
	return nil
}

func (r *RedisCountsRepo) Increment(ctx context.Context, pollID, optionID string) (int64, error) {
	val, err := r.client.HIncrBy(ctx, CountsKey(pollID), optionID, 1).Result()
	if err != nil {
		return 0, fmt.Errorf("hincrby count: %w", err)
	}
	return val, nil
}

func (r *RedisCountsRepo) AcquireRebuildLock(ctx context.Context, pollID string, ttl time.Duration) (bool, error) {
	ok, err := r.client.SetNX(ctx, RebuildLockKey(pollID), "1", ttl).Result()
	if err != nil {
		return false, fmt.Errorf("acquire rebuild lock: %w", err)
	}
	return ok, nil
}

func (r *RedisCountsRepo) ReleaseRebuildLock(ctx context.Context, pollID string) error {
	if err := r.client.Del(ctx, RebuildLockKey(pollID)).Err(); err != nil {
		return fmt.Errorf("release rebuild lock: %w", err)
	}
	return nil
}

func (r *RedisCountsRepo) PublishUpdate(ctx context.Context, pollID string, payload []byte) error {
	if err := r.client.Publish(ctx, UpdatesChannel(pollID), payload).Err(); err != nil {
		return fmt.Errorf("publish update: %w", err)
	}
	return nil
}

func (r *RedisCountsRepo) DeletePollKeys(ctx context.Context, pollID string) error {
	if err := r.client.Del(ctx, CountsKey(pollID), RebuildLockKey(pollID)).Err(); err != nil {
		return fmt.Errorf("delete poll redis keys: %w", err)
	}
	return nil
}
