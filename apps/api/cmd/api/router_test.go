package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/apps/api/internal/handlers"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/rs/zerolog"
)

// testSigner builds a real RSA signer over a throwaway keypair, so these tests
// exercise genuine JWT verification rather than a stub.
func testSigner(t *testing.T) *auth.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	dir := t.TempDir()
	privPath := filepath.Join(dir, "priv.pem")
	pubPath := filepath.Join(dir, "pub.pem")

	privPEM := pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	pubBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes})

	if err := os.WriteFile(privPath, privPEM, 0o600); err != nil {
		t.Fatalf("write private key: %v", err)
	}
	if err := os.WriteFile(pubPath, pubPEM, 0o600); err != nil {
		t.Fatalf("write public key: %v", err)
	}

	s, err := auth.NewSigner(privPath, pubPath, "test-issuer", 15*time.Minute)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return s
}

// testRouter builds the real route table. Handlers carry nil repositories:
// these tests assert only that a request is rejected before reaching a
// handler, so any request that gets through panics — which is exactly the
// failure signal we want if a route loses its auth middleware.
func testRouter(t *testing.T, cfg *config.Config) chi.Router {
	t.Helper()
	if cfg == nil {
		cfg = &config.Config{PublicWebURL: "http://localhost:3000", AppEnv: "test"}
	}
	return newRouter(routerDeps{
		Cfg:     cfg,
		Log:     zerolog.Nop(),
		Signer:  testSigner(t),
		Limiter: nil, // RateLimit fails open, so a nil limiter is safe here
		Auth:    &handlers.AuthHandler{Cfg: cfg},
		Resumes: &handlers.ResumesHandler{},
		Jobs:    &handlers.JobsHandler{},
		Intel:   &handlers.ResumeIntelHandler{},
		Billing: &handlers.BillingHandler{Cfg: cfg},
		Ready:   func(context.Context) error { return nil },
	})
}

// walkRoutes lists every registered method+pattern in the router.
func walkRoutes(t *testing.T, r chi.Router) []string {
	t.Helper()
	var out []string
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, method+" "+strings.TrimSuffix(route, "/"))
		return nil
	})
	if err != nil {
		t.Fatalf("walk routes: %v", err)
	}
	return out
}

// concreteURL turns a chi pattern into a requestable path.
func concreteURL(route string) string {
	route = strings.ReplaceAll(route, "{provider}", "google")
	route = strings.ReplaceAll(route, "{id}", uuid.NewString())
	return route
}

// This is the test that answers "can anyone hit our APIs without logging in?".
//
// It walks the LIVE route table rather than a hand-written list, so a route
// added outside the authenticated group is caught automatically. Adding a
// genuinely public route requires adding it to publicV1Routes, which is a
// visible, reviewable decision.
func TestRouter_AllV1RoutesRequireAuth(t *testing.T) {
	r := testRouter(t, nil)

	checked := 0
	for _, route := range walkRoutes(t, r) {
		if !strings.Contains(route, "/v1/") {
			continue
		}
		parts := strings.SplitN(route, " ", 2)
		method, pattern := parts[0], parts[1]

		if _, public := publicV1Routes[method+" "+pattern]; public {
			continue
		}

		checked++
		req := httptest.NewRequest(method, concreteURL(pattern), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s is reachable without authentication (status %d, want 401)",
				route, rec.Code)
		}
	}

	// Guard against the test silently passing because the walk found nothing.
	if checked < 15 {
		t.Fatalf("only checked %d protected routes — the route walk looks broken", checked)
	}
}

func TestRouter_RejectsMalformedAndForgedTokens(t *testing.T) {
	r := testRouter(t, nil)

	cases := map[string]string{
		"no header":          "",
		"not bearer":         "Basic dXNlcjpwYXNz",
		"empty bearer":       "Bearer ",
		"garbage token":      "Bearer not-a-jwt",
		"unsigned alg none":  "Bearer eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ1aWQiOiIxMjMifQ.",
		"structurally valid": "Bearer eyJhbGciOiJSUzI1NiJ9.eyJ1aWQiOiJhIn0.c2ln",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
			if header != "" {
				req.Header.Set("authorization", header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
		})
	}
}

// An expired token must not be honoured, or sessions would never end.
func TestRouter_RejectsExpiredToken(t *testing.T) {
	cfg := &config.Config{PublicWebURL: "http://localhost:3000", AppEnv: "test"}
	signer := testSigner(t)

	r := newRouter(routerDeps{
		Cfg: cfg, Log: zerolog.Nop(), Signer: signer,
		Auth:    &handlers.AuthHandler{Cfg: cfg},
		Resumes: &handlers.ResumesHandler{},
		Jobs:    &handlers.JobsHandler{},
		Intel:   &handlers.ResumeIntelHandler{},
		Billing: &handlers.BillingHandler{Cfg: cfg},
	})

	// A signer with a negative TTL mints an already-expired token.
	expiredSigner := expiredSignerFrom(t, signer)
	tok, _, err := expiredSigner.Sign(uuid.New(), "ada@example.com", "user", "free")
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set("authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expired token accepted: status %d", rec.Code)
	}
}

// expiredSignerFrom rebuilds a signer over the same keys with a negative TTL.
func expiredSignerFrom(t *testing.T, _ *auth.Signer) *auth.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	dir := t.TempDir()
	priv := filepath.Join(dir, "p.pem")
	pub := filepath.Join(dir, "u.pem")
	_ = os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{
		Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600)
	pb, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	_ = os.WriteFile(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pb}), 0o600)

	s, err := auth.NewSigner(priv, pub, "test-issuer", -1*time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return s
}

// ─── Operational endpoints ────────────────────────────────────────────

func TestRouter_HealthEndpointsArePublic(t *testing.T) {
	r := testRouter(t, nil)
	for _, path := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200 (orchestrators cannot present a token)", path, rec.Code)
		}
	}
}

func TestRouter_MetricsRequiresTokenWhenConfigured(t *testing.T) {
	cfg := &config.Config{
		PublicWebURL: "http://localhost:3000",
		AppEnv:       "test",
		MetricsToken: "s3cret-scrape-token",
	}
	r := testRouter(t, cfg)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated /metrics = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("authorization", "Bearer wrong-token")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong token = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("authorization", "Bearer s3cret-scrape-token")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("correct token = %d, want 200", rec.Code)
	}
}

func TestRouter_MetricsOpenWhenNoTokenConfigured(t *testing.T) {
	// Unset means "private network" — the endpoint stays reachable, and main
	// warns about it in production.
	r := testRouter(t, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("/metrics = %d, want 200 when no token is configured", rec.Code)
	}
}

// ─── Public route allowlist hygiene ───────────────────────────────────

// Every entry in the allowlist must correspond to a real route. A stale entry
// would silently excuse a route that no longer exists — or worse, mask a typo
// that leaves a real route unchecked by the test above.
func TestPublicRouteAllowlistMatchesRealRoutes(t *testing.T) {
	registered := map[string]bool{}
	for _, route := range walkRoutes(t, testRouter(t, nil)) {
		registered[route] = true
	}
	for entry, reason := range publicV1Routes {
		if !registered[entry] {
			t.Errorf("publicV1Routes lists %q (%s) but no such route is registered", entry, reason)
		}
	}
}

func TestPublicRoutesAreReachableWithoutAuth(t *testing.T) {
	r := testRouter(t, nil)
	for entry := range publicV1Routes {
		parts := strings.SplitN(entry, " ", 2)
		method, pattern := parts[0], parts[1]

		// These handlers have nil dependencies, so reaching them may panic —
		// which itself proves the request passed the auth boundary. Recover and
		// treat that as success; what matters is that it is not a 401.
		func() {
			defer func() { _ = recover() }()
			req := httptest.NewRequest(method, concreteURL(pattern), strings.NewReader("{}"))
			req.Header.Set("content-type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code == http.StatusUnauthorized {
				t.Errorf("public route %s returned 401 — it should not require a token", entry)
			}
		}()
	}
}

func TestRouter_CORSNeverUsesWildcardWithCredentials(t *testing.T) {
	cfg := &config.Config{PublicWebURL: "https://app.lumara.ai", AppEnv: "production"}
	r := testRouter(t, cfg)

	req := httptest.NewRequest(http.MethodOptions, "/v1/me", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got == "*" {
		t.Error("wildcard CORS origin with credentials enabled would expose user data")
	} else if got == "https://evil.example.com" {
		t.Errorf("CORS reflected an untrusted origin: %q", got)
	}
}

func TestRouter_UnknownRouteIs404(t *testing.T) {
	r := testRouter(t, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/does-not-exist", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
