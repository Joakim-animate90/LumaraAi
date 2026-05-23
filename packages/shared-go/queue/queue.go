// Package queue is a thin opinionated wrapper around Redis Streams that
// gives us at-least-once delivery, consumer groups, retries with exponential
// backoff, and a dead-letter stream.
//
// Wire layout:
//
//	stream "ai_jobs"      — primary work
//	stream "ai_jobs_dlq"  — terminal failures
//	group  "lumara-workers"
//
// A message body is a JSON-encoded Envelope. The Envelope carries metadata
// (job_id, type, attempt) so the worker never has to round-trip Postgres
// just to know what to do.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	StreamJobs = "ai_jobs"
	StreamDLQ  = "ai_jobs_dlq"
	GroupName  = "lumara-workers"
)

type Envelope struct {
	JobID     uuid.UUID       `json:"job_id"`
	Type      string          `json:"type"`
	UserID    uuid.UUID       `json:"user_id"`
	Attempt   int             `json:"attempt"`
	Max       int             `json:"max"`
	EnqueueAt time.Time       `json:"enqueue_at"`
	Payload   json.RawMessage `json:"payload"`
}

type Client struct {
	rdb *redis.Client
}

func New(url string) (*Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis: %w", err)
	}
	rdb := redis.NewClient(opt)
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &Client{rdb: rdb}, nil
}

func (c *Client) Redis() *redis.Client { return c.rdb }

// EnsureGroup is idempotent — safe to call on every boot.
func (c *Client) EnsureGroup(ctx context.Context) error {
	for _, s := range []string{StreamJobs, StreamDLQ} {
		err := c.rdb.XGroupCreateMkStream(ctx, s, GroupName, "$").Err()
		if err != nil && !isBusyGroup(err) {
			return fmt.Errorf("create group on %s: %w", s, err)
		}
	}
	return nil
}

func isBusyGroup(err error) bool {
	return err != nil && err.Error() == "BUSYGROUP Consumer Group name already exists"
}

// Enqueue publishes a new job. Returns the stream id.
func (c *Client) Enqueue(ctx context.Context, e Envelope) (string, error) {
	if e.Max == 0 {
		e.Max = 5
	}
	if e.EnqueueAt.IsZero() {
		e.EnqueueAt = time.Now().UTC()
	}
	body, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return c.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamJobs,
		Values: map[string]any{"e": body},
	}).Result()
}

// Delivered is what a worker pulls off the stream.
type Delivered struct {
	StreamID string
	Envelope Envelope
}

// Read blocks for up to `block` for new messages assigned to `consumer`.
func (c *Client) Read(ctx context.Context, consumer string, count int64, block time.Duration) ([]Delivered, error) {
	res, err := c.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    GroupName,
		Consumer: consumer,
		Streams:  []string{StreamJobs, ">"},
		Count:    count,
		Block:    block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Delivered
	for _, s := range res {
		for _, m := range s.Messages {
			raw, _ := m.Values["e"].(string)
			var e Envelope
			if err := json.Unmarshal([]byte(raw), &e); err != nil {
				// poison message — XACK and skip to keep the stream moving
				_ = c.rdb.XAck(ctx, StreamJobs, GroupName, m.ID).Err()
				continue
			}
			out = append(out, Delivered{StreamID: m.ID, Envelope: e})
		}
	}
	return out, nil
}

func (c *Client) Ack(ctx context.Context, streamID string) error {
	return c.rdb.XAck(ctx, StreamJobs, GroupName, streamID).Err()
}

// Retry re-enqueues the envelope after a backoff and acks the original delivery.
// If attempts have been exhausted, the envelope is moved to the DLQ instead.
func (c *Client) Retry(ctx context.Context, d Delivered, cause error) error {
	d.Envelope.Attempt++
	if d.Envelope.Attempt >= d.Envelope.Max {
		return c.DeadLetter(ctx, d, cause)
	}
	delay := backoff(d.Envelope.Attempt)
	go func(env Envelope, ack string) {
		t := time.NewTimer(delay)
		defer t.Stop()
		<-t.C
		body, _ := json.Marshal(env)
		_, _ = c.rdb.XAdd(context.Background(), &redis.XAddArgs{
			Stream: StreamJobs,
			Values: map[string]any{"e": body},
		}).Result()
		_ = c.rdb.XAck(context.Background(), StreamJobs, GroupName, ack).Err()
	}(d.Envelope, d.StreamID)
	return nil
}

func (c *Client) DeadLetter(ctx context.Context, d Delivered, cause error) error {
	body, _ := json.Marshal(struct {
		Envelope
		Cause string `json:"cause"`
	}{Envelope: d.Envelope, Cause: cause.Error()})
	if _, err := c.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamDLQ,
		Values: map[string]any{"e": body},
	}).Result(); err != nil {
		return err
	}
	return c.rdb.XAck(ctx, StreamJobs, GroupName, d.StreamID).Err()
}

// ClaimStale moves messages whose PEL idle time exceeds `idle` from any
// consumer to `consumer`. Call this periodically to recover after a crash.
func (c *Client) ClaimStale(ctx context.Context, consumer string, idle time.Duration, count int64) ([]Delivered, error) {
	res, _, err := c.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   StreamJobs,
		Group:    GroupName,
		Consumer: consumer,
		MinIdle:  idle,
		Start:    "0",
		Count:    count,
	}).Result()
	if err != nil {
		return nil, err
	}
	var out []Delivered
	for _, m := range res {
		raw, _ := m.Values["e"].(string)
		var e Envelope
		if json.Unmarshal([]byte(raw), &e) == nil {
			out = append(out, Delivered{StreamID: m.ID, Envelope: e})
		}
	}
	return out, nil
}

// backoff: 200ms * 2^(attempt-1), capped at 30s, with jitter handled by caller if needed.
func backoff(attempt int) time.Duration {
	base := 200 * time.Millisecond
	d := time.Duration(math.Pow(2, float64(attempt-1))) * base
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}
