package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AIJob struct {
	ID             uuid.UUID       `json:"id"`
	UserID         uuid.UUID       `json:"user_id"`
	Type           string          `json:"type"`
	Status         string          `json:"status"`
	Input          json.RawMessage `json:"input,omitempty"`
	IdempotencyKey *string         `json:"idempotency_key,omitempty"`
	Provider       *string         `json:"provider,omitempty"`
	Model          *string         `json:"model,omitempty"`
	Attempt        int             `json:"attempt"`
	MaxAttempts    int             `json:"max_attempts"`
	Error          *string         `json:"error,omitempty"`
	QueuedAt       time.Time       `json:"queued_at"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	CompletedAt    *time.Time      `json:"completed_at,omitempty"`
}

type Jobs struct{ db *pgxpool.Pool }

func NewJobs(db *pgxpool.Pool) *Jobs { return &Jobs{db: db} }

// Create inserts a new job. If idempotencyKey is set and already exists for
// the user, returns the existing job.
func (r *Jobs) Create(ctx context.Context, userID uuid.UUID, jobType string, input any, idempotencyKey string) (*AIJob, bool, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, false, err
	}

	if idempotencyKey != "" {
		// Try fast path: existing?
		existing, err := r.byIdempotency(ctx, userID, idempotencyKey)
		if err == nil {
			return existing, false, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, false, err
		}
	}

	const q = `INSERT INTO ai_jobs (user_id, type, input, idempotency_key)
	           VALUES ($1, $2::ai_job_type, $3, NULLIF($4,''))
	           RETURNING id, user_id, type::text, status::text, input, idempotency_key,
	                     attempt, max_attempts, queued_at`
	j := &AIJob{}
	err = r.db.QueryRow(ctx, q, userID, jobType, raw, idempotencyKey).Scan(
		&j.ID, &j.UserID, &j.Type, &j.Status, &j.Input, &j.IdempotencyKey,
		&j.Attempt, &j.MaxAttempts, &j.QueuedAt,
	)
	if err != nil {
		return nil, false, err
	}
	_ = r.event(ctx, j.ID, "queued", nil)
	return j, true, nil
}

func (r *Jobs) byIdempotency(ctx context.Context, userID uuid.UUID, key string) (*AIJob, error) {
	const q = `SELECT id, user_id, type::text, status::text, input, idempotency_key, attempt, max_attempts, queued_at
	             FROM ai_jobs WHERE user_id=$1 AND idempotency_key=$2`
	j := &AIJob{}
	err := r.db.QueryRow(ctx, q, userID, key).Scan(
		&j.ID, &j.UserID, &j.Type, &j.Status, &j.Input, &j.IdempotencyKey,
		&j.Attempt, &j.MaxAttempts, &j.QueuedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (r *Jobs) ByID(ctx context.Context, id uuid.UUID) (*AIJob, error) {
	const q = `SELECT id, user_id, type::text, status::text, input, idempotency_key, provider, model,
	                  attempt, max_attempts, error, queued_at, started_at, completed_at
	             FROM ai_jobs WHERE id=$1`
	j := &AIJob{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&j.ID, &j.UserID, &j.Type, &j.Status, &j.Input, &j.IdempotencyKey, &j.Provider, &j.Model,
		&j.Attempt, &j.MaxAttempts, &j.Error, &j.QueuedAt, &j.StartedAt, &j.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

func (r *Jobs) ListForUser(ctx context.Context, userID uuid.UUID, limit int) ([]AIJob, error) {
	const q = `SELECT id, user_id, type::text, status::text, input, idempotency_key, provider, model,
	                  attempt, max_attempts, error, queued_at, started_at, completed_at
	             FROM ai_jobs WHERE user_id=$1 ORDER BY queued_at DESC LIMIT $2`
	rows, err := r.db.Query(ctx, q, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AIJob
	for rows.Next() {
		var j AIJob
		if err := rows.Scan(&j.ID, &j.UserID, &j.Type, &j.Status, &j.Input, &j.IdempotencyKey,
			&j.Provider, &j.Model, &j.Attempt, &j.MaxAttempts, &j.Error,
			&j.QueuedAt, &j.StartedAt, &j.CompletedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// MarkProcessing is called by the worker right before invoking the AI provider.
func (r *Jobs) MarkProcessing(ctx context.Context, id uuid.UUID, provider, model string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE ai_jobs SET status='processing', started_at=now(), attempt=attempt+1,
		                    provider=$2, model=$3 WHERE id=$1`,
		id, provider, model)
	_ = r.event(ctx, id, "started", map[string]any{"provider": provider, "model": model})
	return err
}

func (r *Jobs) MarkCompleted(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE ai_jobs SET status='completed', completed_at=now(), error=NULL WHERE id=$1`, id)
	_ = r.event(ctx, id, "completed", nil)
	return err
}

func (r *Jobs) MarkRetrying(ctx context.Context, id uuid.UUID, cause string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE ai_jobs SET status='retrying', error=$2 WHERE id=$1`, id, cause)
	_ = r.event(ctx, id, "retrying", map[string]any{"cause": cause})
	return err
}

func (r *Jobs) MarkFailed(ctx context.Context, id uuid.UUID, cause string, dead bool) error {
	status := "failed"
	if dead {
		status = "dead"
	}
	_, err := r.db.Exec(ctx,
		`UPDATE ai_jobs SET status=$2::ai_job_status, completed_at=now(), error=$3 WHERE id=$1`,
		id, status, cause)
	_ = r.event(ctx, id, status, map[string]any{"cause": cause})
	return err
}

func (r *Jobs) WriteOutput(ctx context.Context, jobID uuid.UUID, content any, in, out, costCents int) error {
	raw, _ := json.Marshal(content)
	_, err := r.db.Exec(ctx,
		`INSERT INTO ai_outputs (job_id, content, tokens_input, tokens_output, cost_cents)
		 VALUES ($1, $2, $3, $4, $5)`,
		jobID, raw, in, out, costCents)
	return err
}

func (r *Jobs) event(ctx context.Context, jobID uuid.UUID, typ string, detail any) error {
	var raw any = json.RawMessage(`{}`)
	if detail != nil {
		b, _ := json.Marshal(detail)
		raw = b
	}
	_, err := r.db.Exec(ctx,
		`INSERT INTO ai_job_events (job_id, type, detail) VALUES ($1,$2,$3)`,
		jobID, typ, raw)
	return err
}

// LatestOutput returns the most recent ai_outputs row for the job (if any).
func (r *Jobs) LatestOutput(ctx context.Context, jobID uuid.UUID) (json.RawMessage, error) {
	var c json.RawMessage
	err := r.db.QueryRow(ctx,
		`SELECT content FROM ai_outputs WHERE job_id=$1 ORDER BY created_at DESC LIMIT 1`,
		jobID).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}
