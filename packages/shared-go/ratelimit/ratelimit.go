// Package ratelimit is a small Redis token-bucket limiter keyed by anything
// (user id, IP, route). Cheap, accurate enough, and survives restarts.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	rdb *redis.Client
}

func New(rdb *redis.Client) *Limiter { return &Limiter{rdb: rdb} }

// Allow returns (true, retryAfter=0) if the request fits in the window,
// (false, retryAfter) otherwise. Window is sliding via INCR + EXPIRE.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	k := "rl:" + key
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.Expire(ctx, k, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, 0, fmt.Errorf("ratelimit: %w", err)
	}
	n := incr.Val()
	if n > int64(limit) {
		ttl, _ := l.rdb.PTTL(ctx, k).Result()
		return false, ttl, nil
	}
	return true, 0, nil
}
