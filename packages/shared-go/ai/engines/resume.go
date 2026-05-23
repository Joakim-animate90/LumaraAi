// Package engines holds the task-specific AI prompts and output parsing.
// Engines are pure: they take a Provider and an input, return a structured result.
// All formatting / system prompts live here so they can be evolved in one place.
package engines

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
)

// ─── Resume optimization ──────────────────────────────────────────────

type ResumeOptimizeInput struct {
	Resume       map[string]any `json:"resume"`
	TargetRole   string         `json:"target_role"`
	TargetCompany string        `json:"target_company,omitempty"`
	JobDescription string       `json:"job_description,omitempty"`
}

type ResumeOptimizeOutput struct {
	OptimizedResume map[string]any   `json:"optimized_resume"`
	ATSScore        float64          `json:"ats_score"`
	Improvements    []ResumeChange   `json:"improvements"`
	MissingKeywords []string         `json:"missing_keywords"`
}

type ResumeChange struct {
	Section string `json:"section"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Why     string `json:"why"`
}

const resumeOptimizeSystem = `You are LumaraAI's ATS optimization engine.
Rewrite the given resume to:
- Maximize ATS (Applicant Tracking System) keyword match for the target role.
- Use measurable, results-driven bullets (action verb + metric + impact).
- Keep facts truthful — never invent employers, dates, or credentials.
- Score the optimized resume 0–100 on ATS-readiness.
Return ONLY valid JSON matching this schema:
{
  "optimized_resume": {...same shape as input...},
  "ats_score": number,
  "improvements": [{"section": str, "before": str, "after": str, "why": str}],
  "missing_keywords": [str]
}`

func OptimizeResume(ctx context.Context, p ai.Provider, model string, in ResumeOptimizeInput) (*ResumeOptimizeOutput, error) {
	user, _ := json.Marshal(in)
	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: resumeOptimizeSystem},
			{Role: ai.RoleUser, Content: string(user)},
		},
		MaxTokens:   4096,
		Temperature: 0.4,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}
	var out ResumeOptimizeOutput
	if err := json.Unmarshal([]byte(resp.Content), &out); err != nil {
		return nil, fmt.Errorf("resume parse: %w (raw=%s)", err, resp.Content)
	}
	return &out, nil
}

// ─── Resume generation from scratch ───────────────────────────────────

type ResumeGenerateInput struct {
	Profile    map[string]any `json:"profile"`
	TargetRole string         `json:"target_role"`
	Tone       string         `json:"tone,omitempty"` // e.g. "concise", "confident"
}

const resumeGenSystem = `You are LumaraAI's resume generator. Produce a clean,
ATS-friendly, single-page resume from the candidate's profile.
Return ONLY JSON with this shape:
{
  "optimized_resume": {
    "header": {"name": str, "email": str, "phone": str, "location": str, "links": [str]},
    "summary": str,
    "experience": [{"company": str, "role": str, "start": str, "end": str, "bullets": [str]}],
    "education": [{"school": str, "degree": str, "year": str}],
    "skills": [str],
    "projects": [{"name": str, "summary": str, "tech": [str]}]
  },
  "ats_score": number,
  "improvements": [],
  "missing_keywords": []
}`

func GenerateResume(ctx context.Context, p ai.Provider, model string, in ResumeGenerateInput) (*ResumeOptimizeOutput, error) {
	user, _ := json.Marshal(in)
	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: resumeGenSystem},
			{Role: ai.RoleUser, Content: string(user)},
		},
		MaxTokens:   4096,
		Temperature: 0.7,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}
	var out ResumeOptimizeOutput
	if err := json.Unmarshal([]byte(resp.Content), &out); err != nil {
		return nil, fmt.Errorf("resume parse: %w", err)
	}
	return &out, nil
}
