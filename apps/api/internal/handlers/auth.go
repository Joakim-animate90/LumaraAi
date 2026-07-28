// Package handlers contains all HTTP handlers. Each handler is a thin layer
// over a service struct so business logic remains testable in isolation.
package handlers

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	apiauth "github.com/lumara-ai/lumara/apps/api/internal/auth"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/oauth"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/auth"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
)

const refreshCookie = "lumara_refresh"

type AuthHandler struct {
	Cfg      *config.Config
	OAuth    *oauth.Registry
	Users    *repo.Users
	Sessions *repo.Sessions
	Signer   *auth.Signer
	Pepper   []byte
	// Revocations kills outstanding access tokens on account deletion.
	// Optional: when nil, deletion still revokes refresh tokens, but an access
	// token remains usable until it expires.
	Revocations *apiauth.Revocations
}

// Start: GET /v1/auth/{provider}/start?return_to=…
func (h *AuthHandler) Start(w http.ResponseWriter, r *http.Request) {
	provName := chi.URLParam(r, "provider")
	prov, ok := h.OAuth.Get(provName)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "unknown_provider", "unknown OAuth provider")
		return
	}
	returnTo := r.URL.Query().Get("return_to")
	if returnTo == "" {
		returnTo = h.Cfg.PublicWebURL + "/dashboard"
	}
	state := auth.NewOAuthState(provName, returnTo, "")
	signed := state.Sign([]byte(h.Cfg.OAuth.StateSecret))

	authURL := prov.Config().AuthCodeURL(signed,
		// Force consent so refresh tokens are issued; safe for first-party.
		oauthAccessType(),
	)
	http.Redirect(w, r, authURL, http.StatusFound)
}

// Callback: GET /v1/auth/{provider}/callback?code=&state=
func (h *AuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	log := logging.From(r.Context())
	provName := chi.URLParam(r, "provider")
	prov, ok := h.OAuth.Get(provName)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "unknown_provider", "unknown OAuth provider")
		return
	}
	q := r.URL.Query()
	if errCode := q.Get("error"); errCode != "" {
		h.redirectWithError(w, r, errCode)
		return
	}
	state, err := auth.ParseOAuthState(q.Get("state"), []byte(h.Cfg.OAuth.StateSecret), 10*time.Minute)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_state", "invalid oauth state")
		return
	}
	if state.Provider != provName {
		httpx.Error(w, http.StatusBadRequest, "bad_state", "provider mismatch")
		return
	}

	tok, err := prov.Config().Exchange(r.Context(), q.Get("code"))
	if err != nil {
		log.Warn().Err(err).Msg("oauth exchange")
		h.redirectWithError(w, r, "exchange_failed")
		return
	}
	profile, err := prov.FetchProfile(r.Context(), tok)
	if err != nil {
		log.Warn().Err(err).Msg("oauth profile")
		h.redirectWithError(w, r, "profile_failed")
		return
	}

	user, _, err := h.Users.UpsertFromOAuth(r.Context(), provName, profile.Sub, profile.Email, profile.Name, profile.AvatarURL)
	if err != nil {
		log.Error().Err(err).Msg("upsert user")
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not create account")
		return
	}

	if err := h.issueTokens(w, r, user); err != nil {
		log.Error().Err(err).Msg("issue tokens")
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not issue tokens")
		return
	}

	// Redirect back to the web app. The web app reads the access token from
	// the hash fragment (#) so it never hits the API access logs.
	target := state.ReturnTo
	if target == "" {
		target = h.Cfg.PublicWebURL + "/dashboard"
	}
	access, _, _ := h.Signer.Sign(user.ID, user.Email, user.Role, user.Plan)
	u, _ := url.Parse(target)
	u.Fragment = "access_token=" + access
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// Refresh: POST /v1/auth/refresh — reads HttpOnly cookie, rotates session.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		httpx.Error(w, http.StatusUnauthorized, "no_refresh", "no refresh token")
		return
	}
	hash := auth.HashRefreshToken(c.Value, h.Pepper)
	old, err := h.Sessions.ByHash(r.Context(), hash)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "bad_refresh", "invalid refresh")
		return
	}
	if time.Now().After(old.ExpiresAt) {
		httpx.Error(w, http.StatusUnauthorized, "expired_refresh", "refresh expired")
		return
	}

	newPlain, _ := auth.GenerateRefreshToken()
	newHash := auth.HashRefreshToken(newPlain, h.Pepper)
	ua := r.UserAgent()
	ip := clientIP(r)
	if _, err := h.Sessions.Rotate(r.Context(), old, newHash, h.Cfg.JWT.RefreshTTL, ua, ip); err != nil {
		httpx.Error(w, http.StatusUnauthorized, "rotation_failed", err.Error())
		return
	}
	user, err := h.Users.ByID(r.Context(), old.UserID)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "no_user", "user gone")
		return
	}
	access, exp, _ := h.Signer.Sign(user.ID, user.Email, user.Role, user.Plan)
	h.setRefreshCookie(w, newPlain)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"access_token": access,
		"expires_at":   exp,
		"user":         user,
	})
}

// Logout: POST /v1/auth/logout — revoke + clear cookie.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(refreshCookie); err == nil && c.Value != "" {
		hash := auth.HashRefreshToken(c.Value, h.Pepper)
		if rt, err := h.Sessions.ByHash(r.Context(), hash); err == nil {
			_ = h.Sessions.Revoke(r.Context(), rt.ID)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.Cfg.IsProd(), SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// Me: GET /v1/me — returns the current user.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	user, err := h.Users.ByID(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "no_user", "user not found")
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

type updateMeReq struct {
	DisplayName string `json:"display_name"`
}

// UpdateMe: PATCH /v1/me — updates user-editable profile fields.
func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body updateMeReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	name := strings.TrimSpace(body.DisplayName)
	if name == "" {
		httpx.Error(w, http.StatusBadRequest, "missing_fields", "display_name required")
		return
	}
	if len(name) > 120 {
		httpx.Error(w, http.StatusBadRequest, "too_long", "display_name too long")
		return
	}
	user, err := h.Users.UpdateProfile(r.Context(), u.ID, name)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

// MyProviders: GET /v1/me/providers — OAuth identities linked to this account.
func (h *AuthHandler) MyProviders(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	accounts, err := h.Users.Providers(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"providers": accounts})
}

// DeleteMe: DELETE /v1/me — soft-deletes the account and revokes all sessions.
func (h *AuthHandler) DeleteMe(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	if err := h.Users.SoftDelete(r.Context(), u.ID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	_ = h.Sessions.RevokeAllForUser(r.Context(), u.ID)

	// Refresh tokens are now dead, but the caller still holds a signed access
	// token that would keep working until it expires. Kill it explicitly —
	// otherwise "delete my account" leaves a usable session behind.
	if h.Revocations != nil {
		if err := h.Revocations.RevokeAllBefore(r.Context(), u.ID); err != nil {
			log := logging.From(r.Context())
			log.Error().Err(err).
				Str("user_id", u.ID.String()).
				Msg("account deleted but access-token revocation failed")
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.Cfg.IsProd(), SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// ─── helpers ──────────────────────────────────────────────────────────

func (h *AuthHandler) issueTokens(w http.ResponseWriter, r *http.Request, user *repo.User) error {
	plain, err := auth.GenerateRefreshToken()
	if err != nil {
		return err
	}
	hash := auth.HashRefreshToken(plain, h.Pepper)
	if _, err := h.Sessions.Issue(r.Context(), user.ID, hash, nil, h.Cfg.JWT.RefreshTTL, r.UserAgent(), clientIP(r)); err != nil {
		return err
	}
	h.setRefreshCookie(w, plain)
	return nil
}

func (h *AuthHandler) setRefreshCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    value,
		Path:     "/",
		Domain:   "",
		HttpOnly: true,
		Secure:   h.Cfg.IsProd(),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(h.Cfg.JWT.RefreshTTL),
	})
}

func (h *AuthHandler) redirectWithError(w http.ResponseWriter, r *http.Request, code string) {
	u, _ := url.Parse(h.Cfg.PublicWebURL + "/login")
	q := u.Query()
	q.Set("error", code)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func clientIP(r *http.Request) net.IP {
	if h := r.Header.Get("x-forwarded-for"); h != "" {
		if comma := indexOf(h, ','); comma > 0 {
			h = h[:comma]
		}
		if ip := net.ParseIP(strip(h)); ip != nil {
			return ip
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(host)
}

func indexOf(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func strip(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}
