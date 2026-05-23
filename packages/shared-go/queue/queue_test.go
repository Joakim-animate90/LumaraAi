package queue

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

// requireRedis skips the test when no REDIS_URL is set so the suite still
// passes in environments that don't run a Redis service.
func requireRedis(t *testing.T) *Client {
	t.Helper()
	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL not set")
	}
	c, err := New(url)
	if err != nil {
		t.Skipf("redis unavailable: %v", err)
	}
	return c
}

func TestEnqueueAndConsume(t *testing.T) {
	c := requireRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := c.EnsureGroup(ctx); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	payload, _ := json.Marshal(map[string]string{"hello": "world"})
	jobID := uuid.New()
	id, err := c.Enqueue(ctx, Envelope{
		JobID:   jobID,
		Type:    "resume_optimization",
		UserID:  uuid.New(),
		Payload: payload,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if id == "" {
		t.Fatal("empty id")
	}

	ds, err := c.Read(ctx, "test-consumer", 10, time.Second)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var got *Delivered
	for _, d := range ds {
		if d.Envelope.JobID == jobID {
			got = &d
			break
		}
	}
	if got == nil {
		t.Fatal("did not receive enqueued job")
	}
	if err := c.Ack(ctx, got.StreamID); err != nil {
		t.Fatalf("ack: %v", err)
	}
}

func TestBackoffBounds(t *testing.T) {
	if d := backoff(1); d < 100*time.Millisecond || d > 500*time.Millisecond {
		t.Fatalf("first backoff out of range: %v", d)
	}
	if d := backoff(20); d != 30*time.Second {
		t.Fatalf("backoff cap broken: %v", d)
	}
}
