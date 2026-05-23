// Package billing is a provider-agnostic billing surface. Stripe is the first
// implementation; a future M-Pesa adapter implements the same interface and
// the rest of the system doesn't change.
package billing

import (
	"context"
	"errors"
)

type Plan string

const (
	PlanFree    Plan = "free"
	PlanPro     Plan = "pro"
	PlanPremium Plan = "premium"
)

// CheckoutResult is what a provider returns when the API asks it to start a
// hosted checkout flow.
type CheckoutResult struct {
	URL       string
	SessionID string
}

type Provider interface {
	Name() string
	Checkout(ctx context.Context, userID, email string, plan Plan, successURL, cancelURL string) (*CheckoutResult, error)
	// HandleWebhook parses a raw signed webhook body and returns 0..N reduced
	// events that the API will apply to subscriptions / users.
	HandleWebhook(ctx context.Context, signatureHeader string, body []byte) ([]Event, error)
}

// Event is the reduced form a provider produces from a raw webhook.
type Event struct {
	ProviderEventID  string
	Type             string // 'subscription.activated' | 'subscription.canceled' | 'invoice.paid' | ...
	UserID           string
	Plan             Plan
	Status           string // active | past_due | canceled | trialing | incomplete
	ProviderSubID    string
	CurrentPeriodEnd int64 // unix seconds, 0 if not applicable
	Raw              []byte
}

var ErrUnknownPlan = errors.New("unknown plan")
