// Command api is the LumaraAI public REST gateway.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimid "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/lumara-ai/lumara/apps/api/internal/billing"
	"github.com/lumara-ai/lumara/apps/api/internal/handlers"
	"github.com/lumara-ai/lumara/apps/api/internal/middleware"
	"github.com/lumara-ai/lumara/apps/api/internal/oauth"
	"github.com/lumara-ai/lumara/apps/api/internal/quota"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/db"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
	"github.com/lumara-ai/lumara/packages/shared-go/ratelimit"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	cfg := config.MustLoad()
	log := logging.New("api", cfg.AppEnv)
	ctx := context.Background()

	// ─── infra ────────────────────────────────────────────────────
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
	rl := ratelimit.New(q.Redis())

	signer, err := auth.NewSigner(cfg.JWT.PrivateKeyPath, cfg.JWT.PublicKeyPath, cfg.JWT.Issuer, cfg.JWT.AccessTTL)
	if err != nil {
		log.Fatal().Err(err).Msg("jwt signer")
	}

	// ─── repositories / services ──────────────────────────────────
	users := repo.NewUsers(database.Pool)
	sessions := repo.NewSessions(database.Pool)
	resumes := repo.NewResumes(database.Pool)
	jobs := repo.NewJobs(database.Pool)
	quotas := quota.New(database.Pool)
	stripe := billing.NewStripe(
		cfg.Billing.StripeSecret, cfg.Billing.StripeWebhookSecret,
		cfg.Billing.StripePricePro, cfg.Billing.StripePricePremium,
	)

	// Refresh token pepper: derived from JWT private key path to keep a
	// secret separate from the database; in prod load from a KMS-backed file.
	pepper := []byte(cfg.JWT.Issuer + ":" + cfg.OAuth.StateSecret)

	// Only register providers that have credentials configured. Unconfigured
	// providers will 404 from /v1/auth/{provider}/start instead of redirecting
	// to a broken consent screen.
	var providers []oauth.Provider
	if cfg.OAuth.Google.ClientID != "" {
		providers = append(providers, oauth.NewGoogle(cfg.OAuth.Google.ClientID, cfg.OAuth.Google.ClientSecret, cfg.OAuth.Google.RedirectURL))
	}
	if cfg.OAuth.GitHub.ClientID != "" {
		providers = append(providers, oauth.NewGitHub(cfg.OAuth.GitHub.ClientID, cfg.OAuth.GitHub.ClientSecret, cfg.OAuth.GitHub.RedirectURL))
	}
	if cfg.OAuth.LinkedIn.ClientID != "" {
		providers = append(providers, oauth.NewLinkedIn(cfg.OAuth.LinkedIn.ClientID, cfg.OAuth.LinkedIn.ClientSecret, cfg.OAuth.LinkedIn.RedirectURL))
	}
	if len(providers) == 0 {
		log.Warn().Msg("no OAuth providers configured — auth will be unavailable")
	}

	authH := &handlers.AuthHandler{
		Cfg:      cfg,
		OAuth:    oauth.NewRegistry(providers...),
		Users:    users,
		Sessions: sessions,
		Signer:   signer,
		Pepper:   pepper,
	}
	resumeH := &handlers.ResumesHandler{Repo: resumes}
	jobsH := &handlers.JobsHandler{Jobs: jobs, Resumes: resumes, Queue: q, Quota: quotas}
	billingH := &handlers.BillingHandler{Cfg: cfg, DB: database.Pool, Stripe: stripe, Users: users}

	// ─── router ──────────────────────────────────────────────────
	r := chi.NewRouter()
	r.Use(chimid.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(log))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{cfg.PublicWebURL},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"authorization", "content-type", "idempotency-key", "x-request-id"},
		ExposedHeaders:   []string{"x-request-id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := database.Ping(c); err != nil {
			http.Error(w, "db down", http.StatusServiceUnavailable)
			return
		}
		if err := q.Redis().Ping(c).Err(); err != nil {
			http.Error(w, "redis down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	r.Handle("/metrics", promhttp.Handler())

	r.Route("/v1", func(r chi.Router) {
		// ─── public ──────────────────────────────────────────
		r.Use(middleware.RateLimit(rl, 120))

		r.Get("/auth/{provider}/start", authH.Start)
		r.Get("/auth/{provider}/callback", authH.Callback)
		r.Post("/auth/refresh", authH.Refresh)
		r.Post("/auth/logout", authH.Logout)

		// Webhooks: NOT behind JWT — signed by provider.
		r.Post("/billing/webhook/stripe", billingH.StripeWebhook)

		// ─── authenticated ───────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAuth(signer))
			r.Use(middleware.RateLimit(rl, 60))

			r.Get("/me", authH.Me)
			r.Patch("/me", authH.UpdateMe)
			r.Delete("/me", authH.DeleteMe)
			r.Get("/me/providers", authH.MyProviders)

			r.Route("/resumes", func(r chi.Router) {
				r.Post("/", resumeH.Create)
				r.Get("/", resumeH.List)
				r.Get("/{id}", resumeH.Get)
				r.Put("/{id}", resumeH.Update)
				r.Delete("/{id}", resumeH.Delete)
			})

			r.Route("/ai", func(r chi.Router) {
				r.Post("/resume/generate", jobsH.GenerateResume)
				r.Post("/resume/optimize", jobsH.OptimizeResume)
				r.Post("/linkedin/optimize", jobsH.OptimizeLinkedIn)
				r.Post("/interview/generate", jobsH.GenerateInterview)
			})

			r.Get("/jobs", jobsH.List)
			r.Get("/jobs/{id}", jobsH.Get)

			r.Post("/billing/checkout", billingH.Checkout)
		})
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.AppPort),
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// ─── lifecycle ───────────────────────────────────────────────
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		log.Info().Str("addr", srv.Addr).Msg("api listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("listen")
		}
	}()
	<-stop
	log.Info().Msg("api shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
