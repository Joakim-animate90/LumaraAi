package engines

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
)

type InterviewInput struct {
	Resume     map[string]any `json:"resume"`
	TargetRole string         `json:"target_role"`
	Company    string         `json:"company,omitempty"`
	Difficulty string         `json:"difficulty"` // junior | mid | senior | staff
	Topics     []string       `json:"topics,omitempty"`
}

type InterviewQA struct {
	Question   string `json:"question"`
	Category   string `json:"category"` // behavioral | technical | system_design | culture
	STARAnswer struct {
		Situation string `json:"situation"`
		Task      string `json:"task"`
		Action    string `json:"action"`
		Result    string `json:"result"`
	} `json:"star_answer"`
	FollowUps []string `json:"follow_ups,omitempty"`
}

type InterviewOutput struct {
	Questions   []InterviewQA `json:"questions"`
	TipsForUser []string      `json:"tips_for_user"`
}

const interviewSystem = `You are LumaraAI's interview preparation engine.
Given the candidate's resume and target role, produce 8 high-signal questions
they're likely to encounter. Cover behavioral, technical, system design (if role
warrants), and culture-fit. For each question, give a STAR-formatted model
answer that draws ONLY from facts in their resume — never invent experience.
Return ONLY JSON matching this exact shape:
{
  "questions": [{
    "question": str,
    "category": "behavioral"|"technical"|"system_design"|"culture",
    "star_answer": {"situation": str, "task": str, "action": str, "result": str},
    "follow_ups": [str]
  }],
  "tips_for_user": [str]
}`

func GenerateInterview(ctx context.Context, p ai.Provider, model string, in InterviewInput) (*InterviewOutput, error) {
	user, _ := json.Marshal(in)
	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: interviewSystem},
			{Role: ai.RoleUser, Content: string(user)},
		},
		MaxTokens:   4096,
		Temperature: 0.6,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}
	var out InterviewOutput
	if err := json.Unmarshal([]byte(resp.Content), &out); err != nil {
		return nil, fmt.Errorf("interview parse: %w", err)
	}
	return &out, nil
}
