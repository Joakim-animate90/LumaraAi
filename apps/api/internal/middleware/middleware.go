// Package middleware contains the cross-cutting HTTP middleware:
// request id, structured logging, JWT auth, RBAC, and rate limiting.
package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
	"github.com/lumara-ai/lumara/packages/shared-go/ratelimit"
	"github.com/rs/zerolog"
)

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get("x-request-id")
		if rid == "" {
			rid = uuid.NewString()
		}
		w.Header().Set("x-request-id", rid)
		next.ServeHTTP(w, r)
	})
}

func Logger(base zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rid := w.Header().Get("x-request-id")
			lw := &statusWriter{ResponseWriter: w, status: 200}
			ctx := logging.With(r.Context(), base.With().Str("rid", rid).Logger())
			next.ServeHTTP(lw, r.WithContext(ctx))
			l := logging.From(ctx)
			l.Info().
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Int("status", lw.status).
				Dur("dur", time.Since(start)).
				Msg("http")
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(c int) {
	s.status = c
	s.ResponseWriter.WriteHeader(c)
}

// RevocationChecker reports whether a user's outstanding access tokens have
// been revoked — on account deletion or a forced global sign-out.
//
// Access tokens are stateless and self-validating, so without this a token
// stays usable for the remainder of its TTL after the account is deleted.
// Implementations must be fast and fail open: an outage in the revocation
// store must not lock every user out of the product.
type RevocationChecker interface {
	IsRevoked(ctx context.Context, userID uuid.UUID, issuedAt time.Time) bool
}

// RequireAuth validates the bearer token and injects the user into context.
// revoked may be nil, which disables the revocation check.
func RequireAuth(s *auth.Signer, revoked RevocationChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				httpx.Error(w, http.StatusUnauthorized, "missing_token", "missing bearer token")
				return
			}
			tok := strings.TrimPrefix(h, "Bearer ")
			claims, err := s.Verify(tok)
			if err != nil {
				httpx.Error(w, http.StatusUnauthorized, "bad_token", "invalid token")
				return
			}

			// A signature-valid token can still be dead: the account may have
			// been deleted since it was issued.
			if revoked != nil {
				issued := time.Time{}
				if claims.IssuedAt != nil {
					issued = claims.IssuedAt.Time
				}
				if revoked.IsRevoked(r.Context(), claims.UserID, issued) {
					httpx.Error(w, http.StatusUnauthorized, "token_revoked",
						"this session is no longer valid")
					return
				}
			}

			ctx := httpx.WithUser(r.Context(), httpx.AuthUser{
				ID:    claims.UserID,
				Email: claims.Email,
				Role:  claims.Role,
				Plan:  claims.Plan,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireMetricsToken guards the Prometheus endpoint with a static bearer
// token. An empty token leaves the endpoint open, which is appropriate when it
// is bound to a private network; main warns when that happens in production.
func RequireMetricsToken(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if token == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := strings.TrimPrefix(r.Header.Get("authorization"), "Bearer ")
			// Constant-time compare: a naive == leaks the token byte by byte
			// to anyone who can measure response timing.
			if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				httpx.Error(w, http.StatusUnauthorized, "unauthorized", "metrics require a valid token")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRole enforces RBAC. Use after RequireAuth.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := httpx.User(r.Context())
			if !ok || u.Role != role {
				httpx.Error(w, http.StatusForbidden, "forbidden", "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimit per-user (if authed) or per-IP. Cheap default for the public API.
func RateLimit(lim *ratelimit.Limiter, perMinute int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.RemoteAddr
			if u, ok := httpx.User(r.Context()); ok {
				key = "u:" + u.ID.String()
			}
			ok, retry, err := lim.Allow(r.Context(), key, perMinute, time.Minute)
			if err != nil {
				// fail open — never let the limiter take the API down
				next.ServeHTTP(w, r)
				return
			}
			if !ok {
				w.Header().Set("retry-after", retry.String())
				httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "slow down")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
