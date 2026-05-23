// Package httpx is HTTP plumbing shared by all handlers:
// JSON helpers, error mapping, context user extraction.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

type ctxUserKey struct{}

type AuthUser struct {
	ID    uuid.UUID
	Email string
	Role  string
	Plan  string
}

func WithUser(ctx context.Context, u AuthUser) context.Context {
	return context.WithValue(ctx, ctxUserKey{}, u)
}

func User(ctx context.Context) (AuthUser, bool) {
	u, ok := ctx.Value(ctxUserKey{}).(AuthUser)
	return u, ok
}

func MustUser(r *http.Request) AuthUser {
	u, ok := User(r.Context())
	if !ok {
		panic("httpx: MustUser without auth middleware")
	}
	return u
}

// ─── responses ────────────────────────────────────────────────────────

func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type ErrorBody struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details any    `json:"details,omitempty"`
}

func Error(w http.ResponseWriter, status int, code, msg string) {
	JSON(w, status, ErrorBody{Error: msg, Code: code})
}

// ─── decoding ─────────────────────────────────────────────────────────

var ErrBadJSON = errors.New("invalid json")

func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)) // 1MB cap
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return ErrBadJSON
	}
	return nil
}
