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
// (false, retryAfter) otherwise.
//
// Fixed window: the counter is created by the first request and expires a
// fixed `window` later, regardless of how much traffic arrives in between.
//
// The expiry MUST be set only when the key is new. Refreshing it on every
// request — which an unconditional EXPIRE does — means the counter never
// expires for anyone making steady requests, so it accumulates until the user
// is locked out and can only recover after a full window of total silence.
// Worse, each rejected request would extend the ban that rejected it, so a
// client that retries can never escape.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	k := "rl:" + key
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, k)
	// ExpireNX sets a TTL only when the key has none — i.e. on the request that
	// created it. Requires Redis 7.0+.
	expire := pipe.ExpireNX(ctx, k, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, 0, fmt.Errorf("ratelimit: %w", err)
	}

	n := incr.Val()

	// Safety net: if ExpireNX did not apply and the key somehow has no TTL, a
	// counter would live forever and permanently ban the key. Repair it.
	if !expire.Val() {
		if ttl, err := l.rdb.TTL(ctx, k).Result(); err == nil && ttl < 0 {
			_ = l.rdb.Expire(ctx, k, window).Err()
		}
	}

	if n > int64(limit) {
		ttl, _ := l.rdb.PTTL(ctx, k).Result()
		if ttl < 0 {
			ttl = window
		}
		return false, ttl, nil
	}
	return true, 0, nil
}
