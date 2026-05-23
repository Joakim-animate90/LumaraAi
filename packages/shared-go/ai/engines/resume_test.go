package engines

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/mock"
)

func TestOptimizeResume_UsesMock(t *testing.T) {
	m := mock.New()
	// Make the mock return a valid optimized JSON so the engine can parse it.
	m.Responder = func(_ ai.CompletionRequest) string {
		out := ResumeOptimizeOutput{
			OptimizedResume: map[string]any{"summary": "Polished."},
			ATSScore:        87,
			Improvements: []ResumeChange{
				{Section: "summary", Before: "did stuff", After: "shipped X", Why: "metric"},
			},
		}
		b, _ := json.Marshal(out)
		return string(b)
	}

	out, err := OptimizeResume(context.Background(), m, "test-model", ResumeOptimizeInput{
		Resume:     map[string]any{"summary": "did stuff"},
		TargetRole: "Senior Engineer",
	})
	if err != nil {
		t.Fatalf("optimize: %v", err)
	}
	if out.ATSScore != 87 {
		t.Fatalf("score wrong: %v", out.ATSScore)
	}
	if len(out.Improvements) != 1 {
		t.Fatalf("improvements wrong: %d", len(out.Improvements))
	}
}

func TestOptimizeResume_BadJSON(t *testing.T) {
	m := mock.New()
	m.Responder = func(_ ai.CompletionRequest) string { return "not json" }
	_, err := OptimizeResume(context.Background(), m, "test-model", ResumeOptimizeInput{})
	if err == nil {
		t.Fatal("expected parse error")
	}
}
