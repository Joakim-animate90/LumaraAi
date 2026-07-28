// Command worker is the LumaraAI background processor. It consumes Redis
// Streams, calls AI providers, writes outputs, and updates job lifecycle.
//
// Scale this horizontally — the Redis consumer group hands each message to
// exactly one consumer.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lumara-ai/lumara/apps/worker/internal/handler"
	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/anthropic"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/mock"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/openai"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/db"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
)

var (
	jobsProcessed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "lumara_worker_jobs_total",
		Help: "Total jobs processed by type and result.",
	}, []string{"type", "result"})
	jobLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "lumara_worker_job_seconds",
		Help:    "End-to-end job processing latency.",
		Buckets: prometheus.ExponentialBuckets(0.1, 2, 10),
	}, []string{"type"})
)

func init() {
	prometheus.MustRegister(jobsProcessed, jobLatency)
}

func main() {
	cfg := config.MustLoad()
	log := logging.New("worker", cfg.AppEnv)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("db open")
	}
	defer database.Close()

	q, err := queue.New(cfg.RedisURL)
	if err != nil {
		log.Fatal().Err(err).Msg("queue")
	}
	if err := q.EnsureGroup(ctx); err != nil {
		log.Fatal().Err(err).Msg("queue group")
	}

	// ─── providers ────────────────────────────────────────────────
	providerOf := func(name string) ai.Provider {
		switch name {
		case "anthropic":
			return anthropic.New(cfg.AI.AnthropicKey, cfg.AI.AnthropicModel)
		case "openai":
			return openai.New(cfg.AI.OpenAIKey, cfg.AI.OpenAIModel)
		case "mock":
			return mock.New()
		default:
			log.Fatal().Str("provider", name).Msg("unknown provider")
			return nil
		}
	}

	resumeProvider, resumeModel := providerOf(cfg.AI.ResumeProv), modelFor(cfg, cfg.AI.ResumeProv)

	reg := handler.New()
	reg.Register("resume_optimization", handler.ResumeOptimize(resumeProvider, resumeModel))
	reg.Register("resume_generation", handler.ResumeGenerate(resumeProvider, resumeModel))
	reg.Register("linkedin_optimization", handler.LinkedInOptimize(providerOf(cfg.AI.LinkedInProv), modelFor(cfg, cfg.AI.LinkedInProv)))
	reg.Register("interview_generation", handler.InterviewGenerate(providerOf(cfg.AI.InterviewProv), modelFor(cfg, cfg.AI.InterviewProv)))

	// Resume Intelligence: document import, JD tailoring, and ATS analysis.
	reg.Register("resume_import", handler.ResumeImport(resumeProvider, resumeModel))
	reg.Register("resume_tailor", handler.ResumeTailor(resumeProvider, resumeModel))
	reg.Register("resume_analysis", handler.ResumeAnalysis(resumeProvider, resumeModel))

	// ─── metrics endpoint ─────────────────────────────────────────
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	srv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.AppPort), Handler: mux}
	go func() {
		log.Info().Str("addr", srv.Addr).Msg("worker metrics listening")
		_ = srv.ListenAndServe()
	}()

	// ─── consumer pool ────────────────────────────────────────────
	consumerID := fmt.Sprintf("worker-%s-%d", hostname(), os.Getpid())
	concurrency := runtime.NumCPU() * 2
	log.Info().Str("consumer", consumerID).Int("concurrency", concurrency).Msg("starting consumer pool")

	jobs := make(chan queue.Delivered, concurrency)
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			workerLoop(ctx, log, database.Pool, q, reg, jobs)
		}()
	}

	// PEL recovery: periodically reclaim messages whose previous consumer died.
	go reclaimLoop(ctx, log, q, consumerID, jobs)
	// Main read loop.
	go readLoop(ctx, log, q, consumerID, jobs)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Info().Msg("worker shutting down")
	cancel()
	close(jobs)
	wg.Wait()
	_ = srv.Shutdown(context.Background())
}

func modelFor(cfg *config.Config, provider string) string {
	switch provider {
	case "anthropic":
		return cfg.AI.AnthropicModel
	case "openai":
		return cfg.AI.OpenAIModel
	default:
		return ""
	}
}

func readLoop(ctx context.Context, log zerolog.Logger, q *queue.Client, consumer string, out chan<- queue.Delivered) {
	for {
		if ctx.Err() != nil {
			return
		}
		ds, err := q.Read(ctx, consumer, 16, 5*time.Second)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			log.Warn().Err(err).Msg("read")
			time.Sleep(time.Second)
			continue
		}
		for _, d := range ds {
			select {
			case out <- d:
			case <-ctx.Done():
				return
			}
		}
	}
}

func reclaimLoop(ctx context.Context, log zerolog.Logger, q *queue.Client, consumer string, out chan<- queue.Delivered) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			ds, err := q.ClaimStale(ctx, consumer, 60*time.Second, 32)
			if err != nil {
				log.Warn().Err(err).Msg("reclaim")
				continue
			}
			for _, d := range ds {
				log.Info().Str("stream_id", d.StreamID).Msg("reclaimed stale message")
				select {
				case out <- d:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}

func workerLoop(ctx context.Context, log zerolog.Logger, dbp *pgxpool.Pool, q *queue.Client, reg *handler.Registry, in <-chan queue.Delivered) {
	for d := range in {
		processOne(ctx, log, dbp, q, reg, d)
	}
}

func processOne(ctx context.Context, log zerolog.Logger, dbp *pgxpool.Pool, q *queue.Client, reg *handler.Registry, d queue.Delivered) {
	start := time.Now()
	jt := d.Envelope.Type
	jobID := d.Envelope.JobID
	llog := log.With().Str("job_id", jobID.String()).Str("type", jt).Logger()

	defer func() {
		jobLatency.WithLabelValues(jt).Observe(time.Since(start).Seconds())
		if r := recover(); r != nil {
			llog.Error().Interface("panic", r).Msg("panic in handler")
			_ = markJob(ctx, dbp, jobID, "failed", fmt.Sprintf("panic: %v", r))
			_ = q.Retry(ctx, d, fmt.Errorf("panic: %v", r))
			jobsProcessed.WithLabelValues(jt, "panic").Inc()
		}
	}()

	h, err := reg.Get(jt)
	if err != nil {
		llog.Error().Err(err).Msg("no handler")
		_ = markJob(ctx, dbp, jobID, "failed", err.Error())
		_ = q.DeadLetter(ctx, d, err)
		jobsProcessed.WithLabelValues(jt, "unknown").Inc()
		return
	}

	if _, err := dbp.Exec(ctx,
		`UPDATE ai_jobs SET status='processing', started_at=now(), attempt=attempt+1 WHERE id=$1`,
		jobID); err != nil {
		llog.Warn().Err(err).Msg("mark processing")
	}
	_ = jobEvent(ctx, dbp, jobID, "started", nil)

	res, err := h(ctx, handler.Context{JobID: jobID, UserID: d.Envelope.UserID, DB: dbp}, d.Envelope.Payload)
	if err != nil {
		llog.Warn().Err(err).Int("attempt", d.Envelope.Attempt+1).Msg("handler failed")
		_ = markJob(ctx, dbp, jobID, "retrying", err.Error())
		_ = jobEvent(ctx, dbp, jobID, "retrying", map[string]any{"error": err.Error()})
		if retryErr := q.Retry(ctx, d, err); retryErr != nil {
			llog.Error().Err(retryErr).Msg("retry/dlq")
		}
		jobsProcessed.WithLabelValues(jt, "retry").Inc()
		return
	}

	rawOut, _ := json.Marshal(res.Output)
	if _, err := dbp.Exec(ctx,
		`INSERT INTO ai_outputs (job_id, content, tokens_input, tokens_output, cost_cents)
		 VALUES ($1, $2, $3, $4, $5)`,
		jobID, rawOut, res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CostCents); err != nil {
		llog.Error().Err(err).Msg("write output")
	}
	if _, err := dbp.Exec(ctx,
		`UPDATE ai_jobs SET status='completed', completed_at=now(), error=NULL, provider=$2, model=$3 WHERE id=$1`,
		jobID, res.Provider, res.Model); err != nil {
		llog.Error().Err(err).Msg("mark completed")
	}
	_ = jobEvent(ctx, dbp, jobID, "completed", map[string]any{
		"tokens_in":  res.Usage.InputTokens,
		"tokens_out": res.Usage.OutputTokens,
		"cost_cents": res.Usage.CostCents,
	})
	_, _ = dbp.Exec(ctx,
		`INSERT INTO usage_logs (user_id, job_id, kind, units, metadata)
		 VALUES ($1, $2, $3, 1, $4)`,
		d.Envelope.UserID, jobID, jt, mustJSON(map[string]any{"provider": res.Provider, "model": res.Model}))

	if err := q.Ack(ctx, d.StreamID); err != nil {
		llog.Warn().Err(err).Msg("ack")
	}
	jobsProcessed.WithLabelValues(jt, "ok").Inc()
}

func markJob(ctx context.Context, dbp *pgxpool.Pool, id uuid.UUID, status, msg string) error {
	_, err := dbp.Exec(ctx,
		`UPDATE ai_jobs SET status=$2::ai_job_status, error=$3 WHERE id=$1`,
		id, status, msg)
	return err
}

func jobEvent(ctx context.Context, dbp *pgxpool.Pool, jobID uuid.UUID, typ string, detail map[string]any) error {
	raw := []byte("{}")
	if detail != nil {
		raw, _ = json.Marshal(detail)
	}
	_, err := dbp.Exec(ctx,
		`INSERT INTO ai_job_events (job_id, type, detail) VALUES ($1,$2,$3)`,
		jobID, typ, raw)
	return err
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}
