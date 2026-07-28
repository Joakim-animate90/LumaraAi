package repo

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RefreshToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	FamilyID   uuid.UUID
	TokenHash  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
}

type Sessions struct{ db *pgxpool.Pool }

func NewSessions(db *pgxpool.Pool) *Sessions { return &Sessions{db: db} }

func (r *Sessions) Issue(ctx context.Context, userID uuid.UUID, tokenHash string, familyID *uuid.UUID, ttl time.Duration, ua string, ip net.IP) (*RefreshToken, error) {
	if familyID == nil {
		f := uuid.New()
		familyID = &f
	}
	const q = `INSERT INTO refresh_tokens (user_id, token_hash, family_id, user_agent, ip, expires_at)
	           VALUES ($1,$2,$3,$4,$5,$6)
	           RETURNING id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by`
	rt := &RefreshToken{}
	err := r.db.QueryRow(ctx, q, userID, tokenHash, *familyID, ua, ip.String(), time.Now().Add(ttl)).Scan(
		&rt.ID, &rt.UserID, &rt.FamilyID, &rt.TokenHash, &rt.ExpiresAt, &rt.RevokedAt, &rt.ReplacedBy,
	)
	return rt, err
}

func (r *Sessions) ByHash(ctx context.Context, hash string) (*RefreshToken, error) {
	const q = `SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by
	             FROM refresh_tokens WHERE token_hash=$1`
	rt := &RefreshToken{}
	err := r.db.QueryRow(ctx, q, hash).Scan(
		&rt.ID, &rt.UserID, &rt.FamilyID, &rt.TokenHash, &rt.ExpiresAt, &rt.RevokedAt, &rt.ReplacedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return rt, err
}

// Rotate revokes `old` and issues a new one in the same family. If `old` was
// already revoked (i.e. reuse detected), the entire family is invalidated.
func (r *Sessions) Rotate(ctx context.Context, old *RefreshToken, newHash string, ttl time.Duration, ua string, ip net.IP) (*RefreshToken, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if old.RevokedAt != nil {
		// Reuse attempted — nuke the family.
		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at=now() WHERE family_id=$1 AND revoked_at IS NULL`,
			old.FamilyID); err != nil {
			return nil, err
		}
		_ = tx.Commit(ctx)
		return nil, errors.New("refresh token reuse detected, family revoked")
	}

	var newID uuid.UUID
	err = tx.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, family_id, user_agent, ip, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		old.UserID, newHash, old.FamilyID, ua, ip.String(), time.Now().Add(ttl)).Scan(&newID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at=now(), replaced_by=$2 WHERE id=$1`,
		old.ID, newID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.byID(ctx, newID)
}

func (r *Sessions) byID(ctx context.Context, id uuid.UUID) (*RefreshToken, error) {
	const q = `SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by
	             FROM refresh_tokens WHERE id=$1`
	rt := &RefreshToken{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&rt.ID, &rt.UserID, &rt.FamilyID, &rt.TokenHash, &rt.ExpiresAt, &rt.RevokedAt, &rt.ReplacedBy,
	)
	return rt, err
}

func (r *Sessions) Revoke(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=now() WHERE id=$1`, id)
	return err
}

// RevokeAllForUser kills every live session, e.g. on account deletion.
func (r *Sessions) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}
