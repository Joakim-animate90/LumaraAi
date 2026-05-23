package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Stripe is a minimal-surface client. We deliberately don't pull in the full
// stripe-go SDK — the surface we touch (Checkout, Webhook) is tiny and
// keeping the dependency footprint small means smaller container images.
type Stripe struct {
	secret        string
	webhookSecret string
	priceByPlan   map[Plan]string
	http          *http.Client
}

func NewStripe(secret, webhookSecret, pricePro, pricePremium string) *Stripe {
	return &Stripe{
		secret:        secret,
		webhookSecret: webhookSecret,
		priceByPlan:   map[Plan]string{PlanPro: pricePro, PlanPremium: pricePremium},
		http:          &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *Stripe) Name() string { return "stripe" }

func (s *Stripe) Checkout(ctx context.Context, userID, email string, plan Plan, successURL, cancelURL string) (*CheckoutResult, error) {
	price, ok := s.priceByPlan[plan]
	if !ok || price == "" {
		return nil, ErrUnknownPlan
	}
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("customer_email", email)
	form.Set("line_items[0][price]", price)
	form.Set("line_items[0][quantity]", "1")
	form.Set("client_reference_id", userID)
	form.Set("metadata[user_id]", userID)
	form.Set("metadata[plan]", string(plan))
	form.Set("subscription_data[metadata][user_id]", userID)
	form.Set("subscription_data[metadata][plan]", string(plan))

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.stripe.com/v1/checkout/sessions",
		strings.NewReader(form.Encode()))
	req.Header.Set("authorization", "Bearer "+s.secret)
	req.Header.Set("content-type", "application/x-www-form-urlencoded")

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("stripe %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &CheckoutResult{URL: out.URL, SessionID: out.ID}, nil
}

func (s *Stripe) HandleWebhook(ctx context.Context, sigHeader string, body []byte) ([]Event, error) {
	if err := verifyStripeSig(sigHeader, body, s.webhookSecret); err != nil {
		return nil, err
	}
	var env struct {
		ID   string          `json:"id"`
		Type string          `json:"type"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}

	switch env.Type {
	case "customer.subscription.created",
		"customer.subscription.updated",
		"customer.subscription.deleted":
		return s.reduceSubscription(env.ID, env.Type, env.Data.Object)
	case "checkout.session.completed":
		// Often the subscription event arrives separately; the session payload
		// is still useful for stamping the user_id from client_reference_id.
		return s.reduceCheckoutSession(env.ID, env.Type, env.Data.Object)
	}
	return nil, nil
}

func (s *Stripe) reduceSubscription(eventID, eventType string, raw json.RawMessage) ([]Event, error) {
	var sub struct {
		ID       string `json:"id"`
		Status   string `json:"status"`
		Metadata struct {
			UserID string `json:"user_id"`
			Plan   string `json:"plan"`
		} `json:"metadata"`
		CurrentPeriodEnd int64 `json:"current_period_end"`
	}
	if err := json.Unmarshal(raw, &sub); err != nil {
		return nil, err
	}
	plan := Plan(sub.Metadata.Plan)
	if plan == "" {
		plan = PlanPro
	}
	if eventType == "customer.subscription.deleted" {
		return []Event{{
			ProviderEventID:  eventID,
			Type:             "subscription.canceled",
			UserID:           sub.Metadata.UserID,
			ProviderSubID:    sub.ID,
			Plan:             PlanFree,
			Status:           "canceled",
			CurrentPeriodEnd: sub.CurrentPeriodEnd,
			Raw:              raw,
		}}, nil
	}
	return []Event{{
		ProviderEventID:  eventID,
		Type:             "subscription.activated",
		UserID:           sub.Metadata.UserID,
		Plan:             plan,
		ProviderSubID:    sub.ID,
		Status:           sub.Status,
		CurrentPeriodEnd: sub.CurrentPeriodEnd,
		Raw:              raw,
	}}, nil
}

func (s *Stripe) reduceCheckoutSession(eventID, eventType string, raw json.RawMessage) ([]Event, error) {
	var sess struct {
		ID                string `json:"id"`
		ClientReferenceID string `json:"client_reference_id"`
		Subscription      string `json:"subscription"`
		Metadata          struct {
			UserID string `json:"user_id"`
			Plan   string `json:"plan"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &sess); err != nil {
		return nil, err
	}
	uid := sess.Metadata.UserID
	if uid == "" {
		uid = sess.ClientReferenceID
	}
	return []Event{{
		ProviderEventID: eventID,
		Type:            "checkout.session.completed",
		UserID:          uid,
		ProviderSubID:   sess.Subscription,
		Plan:            Plan(sess.Metadata.Plan),
		Status:          "active",
		Raw:             raw,
	}}, nil
}

// verifyStripeSig implements the standard Stripe signature scheme (t=…,v1=…).
// We avoid pulling stripe-go just for this; the algorithm is well-documented.
func verifyStripeSig(header string, body []byte, secret string) error {
	if header == "" || secret == "" {
		return errors.New("missing signature or secret")
	}
	var t int64
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			t, _ = strconv.ParseInt(kv[1], 10, 64)
		case "v1":
			sigs = append(sigs, kv[1])
		}
	}
	if t == 0 || len(sigs) == 0 {
		return errors.New("malformed signature")
	}
	if time.Since(time.Unix(t, 0)) > 5*time.Minute {
		return errors.New("signature too old")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(t, 10)))
	mac.Write([]byte{'.'})
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(want), []byte(s)) {
			return nil
		}
	}
	_ = bytes.Compare // silence unused if compiler quirks
	return errors.New("bad signature")
}
