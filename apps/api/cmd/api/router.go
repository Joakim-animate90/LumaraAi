package main

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimid "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/lumara-ai/lumara/apps/api/internal/handlers"
	"github.com/lumara-ai/lumara/apps/api/internal/middleware"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/ratelimit"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog"
)

// routerDeps is everything the HTTP surface needs. Bundling it lets the route
// table be built — and tested — without booting the process.
type routerDeps struct {
	Cfg     *config.Config
	Log     zerolog.Logger
	Signer  *auth.Signer
	Limiter *ratelimit.Limiter
	Revoked middleware.RevocationChecker

	Auth    *handlers.AuthHandler
	Resumes *handlers.ResumesHandler
	Jobs    *handlers.JobsHandler
	Intel   *handlers.ResumeIntelHandler
	Billing *handlers.BillingHandler

	// Ready reports service health for /readyz. Injected so the route table can
	// be built without live infrastructure.
	Ready func(context.Context) error
}

// newRouter builds the complete HTTP surface.
//
// Route placement is the security boundary here: anything registered outside
// the authenticated group below is reachable by anyone on the internet. The
// public set is deliberately tiny and asserted by TestRouter_AllV1RoutesRequireAuth,
// which fails if a new route is added outside the group.
func newRouter(d routerDeps) chi.Router {
	r := chi.NewRouter()
	r.Use(chimid.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(d.Log))
	r.Use(cors.Handler(cors.Options{
		// Never a wildcard: credentials are allowed, so the origin must be exact.
		AllowedOrigins:   []string{d.Cfg.PublicWebURL},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"authorization", "content-type", "idempotency-key", "x-request-id"},
		ExposedHeaders:   []string{"x-request-id", "content-disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// ─── operational ─────────────────────────────────────────────
	// Liveness and readiness carry no user data and must stay reachable by
	// orchestrators that cannot present a token.
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if d.Ready != nil {
			if err := d.Ready(c); err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
		}
		_, _ = w.Write([]byte("ok"))
	})

	// Metrics expose internal operational detail (job volumes, latencies, error
	// rates). Guarded by a static token when METRICS_TOKEN is set; scrapers send
	// it as a bearer. Unset leaves it open, which is fine on a private network
	// but is warned about at startup in production.
	r.Handle("/metrics", middleware.RequireMetricsToken(d.Cfg.MetricsToken)(promhttp.Handler()))

	r.Route("/v1", func(r chi.Router) {
		// ─── public ──────────────────────────────────────────
		// Everything in this block is intentionally unauthenticated. Adding a
		// route here is a security decision — it must not touch user data
		// without verifying identity by some other means.
		r.Group(func(r chi.Router) {
			r.Use(middleware.RateLimit(d.Limiter, 120))

			// OAuth handshake: the user has no token yet, by definition.
			r.Get("/auth/{provider}/start", d.Auth.Start)
			r.Get("/auth/{provider}/callback", d.Auth.Callback)
			// Refresh and logout authenticate via the HttpOnly refresh cookie.
			r.Post("/auth/refresh", d.Auth.Refresh)
			r.Post("/auth/logout", d.Auth.Logout)
			// Stripe webhook: authenticated by signature verification, not JWT.
			r.Post("/billing/webhook/stripe", d.Billing.StripeWebhook)
		})

		// ─── authenticated ───────────────────────────────────
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAuth(d.Signer, d.Revoked))
			r.Use(middleware.RateLimit(d.Limiter, 60))

			r.Get("/me", d.Auth.Me)
			r.Patch("/me", d.Auth.UpdateMe)
			r.Delete("/me", d.Auth.DeleteMe)
			r.Get("/me/providers", d.Auth.MyProviders)

			r.Route("/resumes", func(r chi.Router) {
				// Create accepts a JSON body (unchanged) or a multipart PDF.
				r.Post("/", d.Resumes.Create)
				r.Post("/import", d.Intel.ImportResume)
				r.Get("/", d.Resumes.List)
				r.Get("/{id}", d.Resumes.Get)
				r.Put("/{id}", d.Resumes.Update)
				r.Delete("/{id}", d.Resumes.Delete)
				r.Get("/{id}/export", d.Intel.ExportResume)
			})

			r.Route("/ai", func(r chi.Router) {
				r.Post("/resume/generate", d.Jobs.GenerateResume)
				r.Post("/resume/optimize", d.Jobs.OptimizeResume)
				r.Post("/resume/tailor", d.Intel.TailorResume)
				r.Post("/resume/analyze", d.Intel.AnalyzeResume)
				r.Post("/linkedin/optimize", d.Jobs.OptimizeLinkedIn)
				r.Post("/interview/generate", d.Jobs.GenerateInterview)
			})

			r.Get("/jobs", d.Jobs.List)
			r.Get("/jobs/{id}", d.Jobs.Get)

			r.Post("/billing/checkout", d.Billing.Checkout)
		})
	})

	return r
}

// publicV1Routes is the allowlist of unauthenticated /v1 endpoints, as
// method+path pairs. The security test walks the live route table and requires
// every other /v1 route to reject an anonymous request.
//
// Adding an entry here is an explicit, reviewable decision to expose a route.
var publicV1Routes = map[string]string{
	"GET /v1/auth/{provider}/start":    "OAuth start — the user has no token yet",
	"GET /v1/auth/{provider}/callback": "OAuth callback — provider redirect, state-signed",
	"POST /v1/auth/refresh":            "authenticated by the HttpOnly refresh cookie",
	"POST /v1/auth/logout":             "authenticated by the HttpOnly refresh cookie",
	"POST /v1/billing/webhook/stripe":  "authenticated by Stripe signature",
}
