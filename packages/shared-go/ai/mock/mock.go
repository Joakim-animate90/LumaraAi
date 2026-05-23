// Package mock is a deterministic in-process Provider for tests and local dev.
package mock

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
)

type Provider struct {
	Responder func(ai.CompletionRequest) string
}

func New() *Provider {
	return &Provider{Responder: func(r ai.CompletionRequest) string {
		out := map[string]any{"echo": r.Messages, "note": "mock provider"}
		b, _ := json.Marshal(out)
		return string(b)
	}}
}

func (p *Provider) Name() string { return "mock" }

func (p *Provider) Complete(_ context.Context, req ai.CompletionRequest) (*ai.CompletionResponse, error) {
	if p.Responder == nil {
		return nil, fmt.Errorf("mock: no responder configured")
	}
	return &ai.CompletionResponse{
		Provider: "mock",
		Model:    req.Model,
		Content:  p.Responder(req),
		Usage:    ai.Usage{InputTokens: 0, OutputTokens: 0, CostCents: 0},
	}, nil
}
