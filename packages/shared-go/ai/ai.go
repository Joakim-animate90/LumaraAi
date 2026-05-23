// Package ai defines the provider-agnostic interface our worker uses.
// Implementations live in subpackages (openai/, anthropic/, mock/).
package ai

import (
	"context"
	"errors"
	"time"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

type CompletionRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
	JSONMode    bool      `json:"json_mode,omitempty"`
	// Timeout caps the provider call. The worker is the source of truth on
	// retry/backoff — provider impls should respect this and not retry internally.
	Timeout time.Duration `json:"-"`
}

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	CostCents    int `json:"cost_cents"`
}

type CompletionResponse struct {
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Content  string  `json:"content"`
	Usage    Usage   `json:"usage"`
	Latency  float64 `json:"latency_ms"`
}

type Provider interface {
	Name() string
	Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)
}

// Registry resolves provider names to instances. Use Select() per-engine so the
// API can swap providers via env without redeploying code.
type Registry struct {
	providers map[string]Provider
}

func NewRegistry(ps ...Provider) *Registry {
	r := &Registry{providers: make(map[string]Provider)}
	for _, p := range ps {
		r.providers[p.Name()] = p
	}
	return r
}

var ErrProviderNotFound = errors.New("ai provider not registered")

func (r *Registry) Get(name string) (Provider, error) {
	p, ok := r.providers[name]
	if !ok {
		return nil, ErrProviderNotFound
	}
	return p, nil
}
