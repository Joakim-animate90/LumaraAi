// Package anthropic implements ai.Provider against the Anthropic Messages API.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
)

const endpoint = "https://api.anthropic.com/v1/messages"

type Provider struct {
	apiKey string
	model  string
	http   *http.Client
}

func New(apiKey, defaultModel string) *Provider {
	return &Provider{
		apiKey: apiKey,
		model:  defaultModel,
		http:   &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *Provider) Name() string { return "anthropic" }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model       string    `json:"model"`
	System      string    `json:"system,omitempty"`
	Messages    []message `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature *float64  `json:"temperature,omitempty"`
}

type response struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model string `json:"model"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

type apiError struct {
	Type  string `json:"type"`
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

func (p *Provider) Complete(ctx context.Context, req ai.CompletionRequest) (*ai.CompletionResponse, error) {
	model := req.Model
	if model == "" {
		model = p.model
	}
	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 2048
	}

	// Split system out — Anthropic takes it as a top-level field.
	var sys string
	var msgs []message
	for _, m := range req.Messages {
		if m.Role == ai.RoleSystem {
			if sys != "" {
				sys += "\n\n"
			}
			sys += m.Content
			continue
		}
		msgs = append(msgs, message{Role: string(m.Role), Content: m.Content})
	}

	body := request{
		Model:     model,
		System:    sys,
		Messages:  msgs,
		MaxTokens: maxTokens,
	}
	if req.Temperature > 0 {
		body.Temperature = &req.Temperature
	}
	raw, _ := json.Marshal(body)

	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	httpReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	httpReq.Header.Set("content-type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	start := time.Now()
	resp, err := p.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		buf, _ := io.ReadAll(resp.Body)
		var ae apiError
		_ = json.Unmarshal(buf, &ae)
		return nil, fmt.Errorf("anthropic %d: %s", resp.StatusCode, ae.Error.Message)
	}

	var out response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	var text string
	for _, c := range out.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}

	return &ai.CompletionResponse{
		Provider: "anthropic",
		Model:    out.Model,
		Content:  text,
		Usage: ai.Usage{
			InputTokens:  out.Usage.InputTokens,
			OutputTokens: out.Usage.OutputTokens,
			CostCents:    estimateCost(out.Model, out.Usage.InputTokens, out.Usage.OutputTokens),
		},
		Latency: float64(time.Since(start).Milliseconds()),
	}, nil
}

// estimateCost rounds to whole cents using current public pricing.
// Update as Anthropic publishes new rates; numbers here are conservative.
func estimateCost(model string, in, out int) int {
	// $/1M tokens, very rough defaults
	inRate, outRate := 3.0, 15.0
	switch {
	case containsAny(model, "haiku"):
		inRate, outRate = 0.25, 1.25
	case containsAny(model, "sonnet"):
		inRate, outRate = 3.0, 15.0
	case containsAny(model, "opus"):
		inRate, outRate = 15.0, 75.0
	}
	usd := (float64(in)*inRate + float64(out)*outRate) / 1_000_000
	return int(usd * 100)
}

func containsAny(s string, needles ...string) bool {
	for _, n := range needles {
		for i := 0; i+len(n) <= len(s); i++ {
			if s[i:i+len(n)] == n {
				return true
			}
		}
	}
	return false
}
