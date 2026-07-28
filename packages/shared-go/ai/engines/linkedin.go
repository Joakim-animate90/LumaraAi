package engines

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
)

type LinkedInOptimizeInput struct {
	Headline   string         `json:"headline"`
	About      string         `json:"about"`
	Sections   map[string]any `json:"sections"`
	TargetRole string         `json:"target_role"`
}

type LinkedInOptimizeOutput struct {
	Headline      string         `json:"headline"`
	About         string         `json:"about"`
	Sections      map[string]any `json:"sections"`
	Score         float64        `json:"score"`
	Suggestions   []string       `json:"suggestions"`
	KeywordsAdded []string       `json:"keywords_added"`
}

const linkedinSystem = `You are LumaraAI's LinkedIn profile optimizer.
Rewrite the user's LinkedIn profile to maximize recruiter discoverability for
their target role while keeping their voice. Headlines should be ≤220 chars.
About should be ≤2,600 chars and lead with a one-line hook.
Return ONLY JSON:
{
  "headline": str,
  "about": str,
  "sections": {...same shape as input...},
  "score": number,
  "suggestions": [str],
  "keywords_added": [str]
}`

func OptimizeLinkedIn(ctx context.Context, p ai.Provider, model string, in LinkedInOptimizeInput) (*LinkedInOptimizeOutput, error) {
	user, _ := json.Marshal(in)
	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: linkedinSystem},
			{Role: ai.RoleUser, Content: string(user)},
		},
		MaxTokens:   3000,
		Temperature: 0.5,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}
	var out LinkedInOptimizeOutput
	if err := json.Unmarshal([]byte(resp.Content), &out); err != nil {
		return nil, fmt.Errorf("linkedin parse: %w", err)
	}
	return &out, nil
}
