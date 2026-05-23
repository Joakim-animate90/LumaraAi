// Package handler holds per-job-type handlers. Adding a new job type means
// writing a new handler and registering it here — no changes to the runtime.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/engines"
)

type Context struct {
	JobID  uuid.UUID
	UserID uuid.UUID
	DB     *pgxpool.Pool
}

type Result struct {
	Output   any
	Provider string
	Model    string
	Usage    ai.Usage
}

type Handler func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error)

type Registry struct {
	handlers map[string]Handler
}

func New() *Registry { return &Registry{handlers: map[string]Handler{}} }

func (r *Registry) Register(jobType string, h Handler) { r.handlers[jobType] = h }

var ErrUnknownType = errors.New("unknown job type")

func (r *Registry) Get(jobType string) (Handler, error) {
	h, ok := r.handlers[jobType]
	if !ok {
		return nil, ErrUnknownType
	}
	return h, nil
}

// ─── built-in handlers ────────────────────────────────────────────────

// ResumeOptimization handler.
func ResumeOptimize(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in engines.ResumeOptimizeInput
		// Also pull resume_id so we can persist the optimized content back to resumes.
		var meta struct {
			ResumeID string `json:"resume_id"`
		}
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		_ = json.Unmarshal(payload, &meta)

		c, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		out, err := engines.OptimizeResume(c, provider, model, in)
		if err != nil {
			return nil, err
		}
		if meta.ResumeID != "" {
			if rid, perr := uuid.Parse(meta.ResumeID); perr == nil {
				_, _ = hctx.DB.Exec(ctx,
					`UPDATE resumes SET content=$2, ats_score=$3 WHERE id=$1`,
					rid, mustJSON(out.OptimizedResume), out.ATSScore)
			}
		}
		return &Result{Output: out, Provider: provider.Name(), Model: model}, nil
	}
}

func ResumeGenerate(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in engines.ResumeGenerateInput
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		c, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		out, err := engines.GenerateResume(c, provider, model, in)
		if err != nil {
			return nil, err
		}
		// Persist the new resume so the dashboard immediately sees it.
		_, _ = hctx.DB.Exec(ctx,
			`INSERT INTO resumes (user_id, title, content, ats_score)
			 VALUES ($1, $2, $3, $4)`,
			hctx.UserID, "AI-generated resume", mustJSON(out.OptimizedResume), out.ATSScore)
		return &Result{Output: out, Provider: provider.Name(), Model: model}, nil
	}
}

func LinkedInOptimize(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in engines.LinkedInOptimizeInput
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, err
		}
		c, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		out, err := engines.OptimizeLinkedIn(c, provider, model, in)
		if err != nil {
			return nil, err
		}
		_, _ = hctx.DB.Exec(ctx,
			`INSERT INTO linkedin_profiles (user_id, headline, about, sections, last_score)
			 VALUES ($1,$2,$3,$4,$5)
			 ON CONFLICT DO NOTHING`,
			hctx.UserID, out.Headline, out.About, mustJSON(out.Sections), out.Score)
		return &Result{Output: out, Provider: provider.Name(), Model: model}, nil
	}
}

func InterviewGenerate(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in engines.InterviewInput
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, err
		}
		c, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		out, err := engines.GenerateInterview(c, provider, model, in)
		if err != nil {
			return nil, err
		}
		return &Result{Output: out, Provider: provider.Name(), Model: model}, nil
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
