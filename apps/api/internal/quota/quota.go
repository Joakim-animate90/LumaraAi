// Package quota enforces plan-based usage limits at enqueue time.
// Counts are read from usage_logs (last 30d) so they survive restarts and are
// the same numbers we bill / display in the dashboard.
package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
)

type Enforcer struct {
	db     *pgxpool.Pool
	limits map[string]map[string]int // plan -> kind -> limit (per month). -1 = unlimited.
}

func New(db *pgxpool.Pool) *Enforcer {
	return &Enforcer{
		db: db,
		limits: map[string]map[string]int{
			"free": {
				"resume_generation":     3,
				"resume_optimization":   3,
				"linkedin_optimization": 1,
				"interview_generation":  1,
				"resume_import":         3,
				"resume_tailor":         3,
				"resume_analysis":       10,
			},
			"pro": {
				"resume_generation":     50,
				"resume_optimization":   100,
				"linkedin_optimization": 20,
				"interview_generation":  20,
				"resume_import":         50,
				"resume_tailor":         100,
				"resume_analysis":       500,
			},
			"premium": {
				"resume_generation":     -1,
				"resume_optimization":   -1,
				"linkedin_optimization": -1,
				"interview_generation":  -1,
				"resume_import":         -1,
				"resume_tailor":         -1,
				"resume_analysis":       -1,
			},
		},
	}
}

func (e *Enforcer) Check(ctx context.Context, u httpx.AuthUser, kind string) error {
	plan := u.Plan
	if plan == "" {
		plan = "free"
	}
	planLimits, ok := e.limits[plan]
	if !ok {
		return nil // unknown plan — fail open, we'd rather serve than 500
	}
	limit, ok := planLimits[kind]
	if !ok {
		return nil
	}
	if limit < 0 {
		return nil
	}

	var used int
	const q = `SELECT COUNT(*) FROM usage_logs
	             WHERE user_id=$1 AND kind=$2 AND created_at > now() - interval '30 days'`
	if err := e.db.QueryRow(ctx, q, u.ID, kind).Scan(&used); err != nil {
		return nil // observability problem, not a billing one
	}
	if used >= limit {
		return fmt.Errorf("plan %q allows %d %s/month; you've used %d. upgrade to continue", plan, limit, kind, used)
	}
	return nil
}

// Record is called by the worker on success so quota math reflects work done,
// not work attempted.
func (e *Enforcer) Record(ctx context.Context, userID string, kind string) error {
	_, err := e.db.Exec(ctx,
		`INSERT INTO usage_logs (user_id, kind, units) VALUES ($1::uuid, $2, 1)`,
		userID, kind)
	return err
}

// LimitsFor returns the limit map for a plan — handy for the /v1/me payload.
func (e *Enforcer) LimitsFor(plan string) map[string]int {
	if l, ok := e.limits[plan]; ok {
		return l
	}
	return e.limits["free"]
}

// Snapshot adds a usage record without going through enforcement; used by
// admin tools / migrations.
func (e *Enforcer) Snapshot(ctx context.Context, userID string, kind string, n int) error {
	_, err := e.db.Exec(ctx,
		`INSERT INTO usage_logs (user_id, kind, units) VALUES ($1::uuid, $2, $3)`,
		userID, kind, n)
	return err
}

// Window is the rolling window used for quota math, exposed for tests.
const Window = 30 * 24 * time.Hour
