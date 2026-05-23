package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lumara-ai/lumara/apps/api/internal/billing"
	"github.com/lumara-ai/lumara/apps/api/internal/httpx"
	"github.com/lumara-ai/lumara/apps/api/internal/repo"
	"github.com/lumara-ai/lumara/packages/shared-go/config"
	"github.com/lumara-ai/lumara/packages/shared-go/logging"
)

type BillingHandler struct {
	Cfg      *config.Config
	DB       *pgxpool.Pool
	Stripe   *billing.Stripe
	Users    *repo.Users
}

type checkoutReq struct {
	Plan string `json:"plan"`
}

// Checkout: POST /v1/billing/checkout — returns a hosted-checkout URL.
func (h *BillingHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	u := httpx.MustUser(r)
	var body checkoutReq
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_json", "invalid body")
		return
	}
	plan := billing.Plan(body.Plan)
	if plan != billing.PlanPro && plan != billing.PlanPremium {
		httpx.Error(w, http.StatusBadRequest, "bad_plan", "plan must be pro or premium")
		return
	}
	res, err := h.Stripe.Checkout(r.Context(), u.ID.String(), u.Email, plan,
		h.Cfg.PublicWebURL+"/billing/success?session_id={CHECKOUT_SESSION_ID}",
		h.Cfg.PublicWebURL+"/billing/cancel")
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "checkout_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"url": res.URL, "session_id": res.SessionID})
}

// Webhook: POST /v1/billing/webhook/stripe — Stripe sends events here.
func (h *BillingHandler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	log := logging.From(r.Context())

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	events, err := h.Stripe.HandleWebhook(r.Context(), r.Header.Get("stripe-signature"), body)
	if err != nil {
		log.Warn().Err(err).Msg("stripe webhook reject")
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for _, ev := range events {
		if err := h.applyEvent(r.Context(), ev); err != nil {
			log.Error().Err(err).Msg("apply billing event")
			// don't 500 — Stripe will retry; we want to ack what we *did* apply
		}
	}
	w.WriteHeader(http.StatusOK)
}

func (h *BillingHandler) applyEvent(ctx context.Context, ev billing.Event) error {
	// 1. Persist the raw event for audit. UNIQUE(provider, event_id) makes
	//    this idempotent — Stripe re-deliveries are no-ops.
	if _, err := h.DB.Exec(ctx,
		`INSERT INTO billing_events (provider, event_id, type, payload)
		 VALUES ('stripe', $1, $2, $3)
		 ON CONFLICT (provider, event_id) DO NOTHING`,
		ev.ProviderEventID, ev.Type, json.RawMessage(ev.Raw)); err != nil {
		return err
	}

	if ev.UserID == "" {
		return nil // probably a non-user event
	}

	// 2. Upsert subscription and update user.plan.
	switch ev.Type {
	case "subscription.activated":
		periodEnd := time.Unix(ev.CurrentPeriodEnd, 0)
		if _, err := h.DB.Exec(ctx,
			`INSERT INTO subscriptions (user_id, provider, provider_sub_id, plan, status, current_period_end)
			 VALUES ($1::uuid, 'stripe', $2, $3::plan_tier, $4::sub_status, $5)
			 ON CONFLICT (provider, provider_sub_id)
			 DO UPDATE SET plan=EXCLUDED.plan, status=EXCLUDED.status, current_period_end=EXCLUDED.current_period_end`,
			ev.UserID, ev.ProviderSubID, ev.Plan, ev.Status, periodEnd); err != nil {
			return err
		}
		if ev.Status == "active" || ev.Status == "trialing" {
			return h.setPlan(ctx, ev.UserID, string(ev.Plan))
		}
	case "subscription.canceled":
		if _, err := h.DB.Exec(ctx,
			`UPDATE subscriptions SET status='canceled' WHERE provider='stripe' AND provider_sub_id=$1`,
			ev.ProviderSubID); err != nil {
			return err
		}
		return h.setPlan(ctx, ev.UserID, "free")
	}
	return nil
}

func (h *BillingHandler) setPlan(ctx context.Context, userIDStr, plan string) error {
	_, err := h.DB.Exec(ctx, `UPDATE users SET plan=$2::plan_tier WHERE id=$1::uuid`, userIDStr, plan)
	return err
}
