package ratelimit

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// newTestLimiter connects to a local Redis, skipping when none is available so
// the suite still runs on a machine without it.
func newTestLimiter(t *testing.T) (*Limiter, *redis.Client) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379", DB: 15})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("redis unavailable: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(context.Background()).Err()
		_ = rdb.Close()
	})
	_ = rdb.FlushDB(context.Background()).Err()
	return New(rdb), rdb
}

func TestAllow_PermitsUpToLimitThenRejects(t *testing.T) {
	l, _ := newTestLimiter(t)
	ctx := context.Background()

	for i := 1; i <= 5; i++ {
		ok, _, err := l.Allow(ctx, "user-a", 5, time.Minute)
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		if !ok {
			t.Fatalf("request %d rejected, expected the first 5 to pass", i)
		}
	}
	ok, retry, err := l.Allow(ctx, "user-a", 5, time.Minute)
	if err != nil {
		t.Fatalf("allow: %v", err)
	}
	if ok {
		t.Fatal("6th request should be rejected")
	}
	if retry <= 0 {
		t.Errorf("retry-after = %v, want a positive duration", retry)
	}
}

// The regression that locked a real user out: an unconditional EXPIRE on every
// request refreshed the TTL, so under steady traffic the window never closed.
// The user could only recover after a full window of total silence — and every
// rejected retry extended the ban that rejected it.
//
// The invariant is that the window counts DOWN under traffic; it must never be
// pushed back by new requests.
func TestAllow_TrafficDoesNotExtendTheWindow(t *testing.T) {
	l, rdb := newTestLimiter(t)
	ctx := context.Background()
	const window = 4 * time.Second

	// Open the window and blow through the budget.
	for i := 0; i < 5; i++ {
		_, _, _ = l.Allow(ctx, "user-b", 2, window)
	}
	start, err := rdb.PTTL(ctx, "rl:user-b").Result()
	if err != nil {
		t.Fatalf("pttl: %v", err)
	}

	// Keep requesting, exactly as a retrying client would.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, _, _ = l.Allow(ctx, "user-b", 2, window)
		time.Sleep(100 * time.Millisecond)
	}

	after, err := rdb.PTTL(ctx, "rl:user-b").Result()
	if err != nil {
		t.Fatalf("pttl: %v", err)
	}
	// With the bug, `after` would be back at ~window. Allow generous slack for
	// scheduling; the point is that it moved substantially toward zero.
	if after >= start-time.Second {
		t.Fatalf("window was extended by traffic: ttl went %v → %v after 2s of "+
			"requests; it should have counted down", start, after)
	}
}

// Once the window elapses, a previously limited caller is served again.
func TestAllow_RecoversAfterWindow(t *testing.T) {
	l, _ := newTestLimiter(t)
	ctx := context.Background()
	const window = 1500 * time.Millisecond

	for i := 0; i < 3; i++ {
		_, _, _ = l.Allow(ctx, "user-d", 2, window)
	}
	if ok, _, _ := l.Allow(ctx, "user-d", 2, window); ok {
		t.Fatal("budget should be exhausted")
	}

	time.Sleep(window + 300*time.Millisecond)

	if ok, _, err := l.Allow(ctx, "user-d", 2, window); err != nil || !ok {
		t.Fatalf("still limited after the window elapsed (ok=%v err=%v)", ok, err)
	}
}

func TestAllow_CounterAlwaysCarriesTTL(t *testing.T) {
	l, rdb := newTestLimiter(t)
	ctx := context.Background()

	for i := 0; i < 4; i++ {
		_, _, _ = l.Allow(ctx, "user-c", 2, time.Minute)
	}
	// A counter with no expiry is a permanent ban.
	ttl, err := rdb.TTL(ctx, "rl:user-c").Result()
	if err != nil {
		t.Fatalf("ttl: %v", err)
	}
	if ttl < 0 {
		t.Fatalf("counter has no TTL (%v) — it would ban the key forever", ttl)
	}
	if ttl > time.Minute {
		t.Errorf("ttl = %v, longer than the window", ttl)
	}
}

func TestAllow_KeysAreIsolated(t *testing.T) {
	l, _ := newTestLimiter(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		_, _, _ = l.Allow(ctx, "tenant-1", 3, time.Minute)
	}
	if ok, _, _ := l.Allow(ctx, "tenant-1", 3, time.Minute); ok {
		t.Fatal("tenant-1 should be exhausted")
	}
	// One noisy user must not rate-limit everyone else.
	if ok, _, _ := l.Allow(ctx, "tenant-2", 3, time.Minute); !ok {
		t.Fatal("tenant-2 was limited by tenant-1's traffic")
	}
}
