package repo

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Resume struct {
	ID            uuid.UUID       `json:"id"`
	UserID        uuid.UUID       `json:"user_id"`
	Title         string          `json:"title"`
	Content       json.RawMessage `json:"content"`
	TargetRole    *string         `json:"target_role,omitempty"`
	TargetCompany *string         `json:"target_company,omitempty"`
	ATSScore      *float64        `json:"ats_score"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type Resumes struct{ db *pgxpool.Pool }

func NewResumes(db *pgxpool.Pool) *Resumes { return &Resumes{db: db} }

func (r *Resumes) Create(ctx context.Context, userID uuid.UUID, title string, content any) (*Resume, error) {
	raw, _ := json.Marshal(content)
	const q = `INSERT INTO resumes (user_id, title, content) VALUES ($1,$2,$3)
	           RETURNING id, user_id, title, content, target_role, target_company, ats_score, created_at, updated_at`
	res := &Resume{}
	if err := r.db.QueryRow(ctx, q, userID, title, raw).Scan(
		&res.ID, &res.UserID, &res.Title, &res.Content, &res.TargetRole,
		&res.TargetCompany, &res.ATSScore, &res.CreatedAt, &res.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return res, nil
}

func (r *Resumes) ByID(ctx context.Context, id uuid.UUID) (*Resume, error) {
	const q = `SELECT id, user_id, title, content, target_role, target_company, ats_score, created_at, updated_at
	             FROM resumes WHERE id=$1`
	res := &Resume{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&res.ID, &res.UserID, &res.Title, &res.Content, &res.TargetRole,
		&res.TargetCompany, &res.ATSScore, &res.CreatedAt, &res.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return res, err
}

func (r *Resumes) ListForUser(ctx context.Context, userID uuid.UUID) ([]Resume, error) {
	const q = `SELECT id, user_id, title, content, target_role, target_company, ats_score, created_at, updated_at
	             FROM resumes WHERE user_id=$1 ORDER BY updated_at DESC`
	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Resume
	for rows.Next() {
		var res Resume
		if err := rows.Scan(&res.ID, &res.UserID, &res.Title, &res.Content,
			&res.TargetRole, &res.TargetCompany, &res.ATSScore, &res.CreatedAt, &res.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, rows.Err()
}

// UpdateContent patches a resume. Nil title/content/atsScore leave the
// existing value untouched, so callers can rename without resending content.
func (r *Resumes) UpdateContent(ctx context.Context, id uuid.UUID, title *string, content map[string]any, atsScore *float64) error {
	var raw []byte
	if content != nil {
		raw, _ = json.Marshal(content)
	}
	_, err := r.db.Exec(ctx,
		`UPDATE resumes SET
		   title      = COALESCE(NULLIF($2, ''), title),
		   content    = COALESCE($3, content),
		   ats_score  = COALESCE($4, ats_score),
		   updated_at = now()
		 WHERE id=$1`,
		id, title, raw, atsScore)
	return err
}

func (r *Resumes) Delete(ctx context.Context, id, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM resumes WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}
