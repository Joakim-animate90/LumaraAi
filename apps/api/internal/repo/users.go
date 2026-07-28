// Package repo holds Postgres data access. One file per aggregate.
// Repositories return domain structs; HTTP/serialization is the handler's job.
package repo

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Role        string    `json:"role"`
	Plan        string    `json:"plan"`
	CreatedAt   time.Time `json:"created_at"`
}

type OAuthAccount struct {
	Provider    string     `json:"provider"`
	ProviderSub string     `json:"provider_sub"`
	Email       string     `json:"email"`
	Scope       string     `json:"scope"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

type Users struct{ db *pgxpool.Pool }

func NewUsers(db *pgxpool.Pool) *Users { return &Users{db: db} }

var ErrNotFound = errors.New("not found")

func (r *Users) ByID(ctx context.Context, id uuid.UUID) (*User, error) {
	const q = `SELECT id, email, display_name, COALESCE(avatar_url,''), role::text, plan::text, created_at
	             FROM users WHERE id=$1 AND deleted_at IS NULL`
	var u User
	err := r.db.QueryRow(ctx, q, id).Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.Role, &u.Plan, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UpsertFromOAuth atomically creates or updates a user and the oauth_accounts
// linkage. Returns the user and whether it was just created.
func (r *Users) UpsertFromOAuth(ctx context.Context, provider, sub, email, name, avatar string) (*User, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	// 1. Look up existing oauth account.
	var userID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT user_id FROM oauth_accounts WHERE provider=$1 AND provider_sub=$2`,
		provider, sub).Scan(&userID)

	created := false
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// 2a. No oauth link. Try to find a user by email.
		err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email=$1 AND deleted_at IS NULL`, email).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			// 2b. Create user.
			err = tx.QueryRow(ctx,
				`INSERT INTO users (email, display_name, avatar_url) VALUES ($1,$2,$3) RETURNING id`,
				email, name, avatar).Scan(&userID)
			if err != nil {
				return nil, false, err
			}
			created = true
		} else if err != nil {
			return nil, false, err
		}
		// 3. Link the oauth account.
		if _, err = tx.Exec(ctx,
			`INSERT INTO oauth_accounts (user_id, provider, provider_sub, email) VALUES ($1,$2::oauth_provider,$3,$4)`,
			userID, provider, sub, email); err != nil {
			return nil, false, err
		}
	case err == nil:
		// already linked — refresh profile fields opportunistically
		if _, err = tx.Exec(ctx,
			`UPDATE users SET display_name=COALESCE(NULLIF($2,''), display_name), avatar_url=COALESCE(NULLIF($3,''), avatar_url) WHERE id=$1`,
			userID, name, avatar); err != nil {
			return nil, false, err
		}
	default:
		return nil, false, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	u, err := r.ByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	return u, created, nil
}

// UpdateProfile changes the user-editable fields and returns the fresh row.
func (r *Users) UpdateProfile(ctx context.Context, id uuid.UUID, displayName string) (*User, error) {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET display_name=$2, updated_at=now() WHERE id=$1 AND deleted_at IS NULL`,
		id, displayName)
	if err != nil {
		return nil, err
	}
	return r.ByID(ctx, id)
}

// Providers lists the OAuth identities linked to a user.
func (r *Users) Providers(ctx context.Context, id uuid.UUID) ([]OAuthAccount, error) {
	rows, err := r.db.Query(ctx,
		`SELECT provider::text, provider_sub, COALESCE(email::text,''), COALESCE(scope,''), expires_at
		   FROM oauth_accounts WHERE user_id=$1 ORDER BY provider`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OAuthAccount{}
	for rows.Next() {
		var a OAuthAccount
		if err := rows.Scan(&a.Provider, &a.ProviderSub, &a.Email, &a.Scope, &a.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SoftDelete marks the account deleted. Rows cascade on hard delete later;
// soft delete keeps billing history intact while locking the user out.
func (r *Users) SoftDelete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET deleted_at=now(), updated_at=now() WHERE id=$1 AND deleted_at IS NULL`, id)
	return err
}

// SetPlan changes a user's plan tier. Called by the billing reducer.
func (r *Users) SetPlan(ctx context.Context, id uuid.UUID, plan string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET plan=$2::plan_tier WHERE id=$1`, id, plan)
	return err
}
