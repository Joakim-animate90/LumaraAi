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

	apiauth "github.com/lumara-ai/lumara/apps/api/internal/auth"
	"github.com/lumara-ai/lumara/apps/api/internal/billing"
	"github.com/lumara-ai/lumara/apps/api/internal/handlers"
	"github.com/lumara-ai/lumara/apps/api/internal/oauth"
	"github.com/lumara-ai/lumara/apps/api/internal/quota"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/db"
	"github.com/lumara-ai/lumara/packages/shared-go/docparse"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
	"github.com/lumara-ai/lumara/packages/shared-go/queue"
	"github.com/lumara-ai/lumara/packages/shared-go/ratelimit"
)

func main() {
	// Must run first: the container healthcheck invokes this same binary, and
	// falling through to normal startup would boot a second server.
	runSelfCheckIfRequested()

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
	// Document parsing. OCR is opt-in and degrades to unavailable when the
	// binaries are absent, so a deployment without tesseract still boots and
	// simply reports that scanned PDFs cannot be read.
	var parserOpts []docparse.Option
	if os.Getenv("OCR_ENABLED") == "true" {
		if ocr := docparse.NewTesseractOCR(); ocr.Available() {
			parserOpts = append(parserOpts, docparse.WithOCR(ocr))
			log.Info().Msg("OCR enabled (tesseract)")
		} else {
			log.Warn().Msg("OCR_ENABLED set but tesseract/pdftoppm not found — scanned PDFs will be rejected")
		}
	}
	parser := docparse.NewParser(parserOpts...)

	intelH := &handlers.ResumeIntelHandler{
		Jobs: jobs, Resumes: resumes, Queue: q, Quota: quotas, Parser: parser,
	}
	resumeH := &handlers.ResumesHandler{Repo: resumes, Intel: intelH}
	jobsH := &handlers.JobsHandler{Jobs: jobs, Resumes: resumes, Queue: q, Quota: quotas}
	billingH := &handlers.BillingHandler{Cfg: cfg, DB: database.Pool, Stripe: stripe, Users: users}

	// ─── router ──────────────────────────────────────────────────
	revocations := apiauth.NewRevocations(q.Redis(), cfg.JWT.AccessTTL)
	authH.Revocations = revocations

	if cfg.MetricsToken == "" && cfg.IsProd() {
		log.Warn().Msg("METRICS_TOKEN is unset — /metrics is publicly readable")
	}

	r := newRouter(routerDeps{
		Cfg:     cfg,
		Log:     log,
		Signer:  signer,
		Limiter: rl,
		Revoked: revocations,
		Auth:    authH,
		Resumes: resumeH,
		Jobs:    jobsH,
		Intel:   intelH,
		Billing: billingH,
		Ready: func(c context.Context) error {
			if err := database.Ping(c); err != nil {
				return fmt.Errorf("db down: %w", err)
			}
			if err := q.Redis().Ping(c).Err(); err != nil {
				return fmt.Errorf("redis down: %w", err)
			}
			return nil
		},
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
