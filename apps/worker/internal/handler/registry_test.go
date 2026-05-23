package handler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/mock"
)

func TestRegistry_UnknownType(t *testing.T) {
	r := New()
	_, err := r.Get("missing")
	if !errors.Is(err, ErrUnknownType) {
		t.Fatalf("expected ErrUnknownType, got %v", err)
	}
}

func TestRegistry_ResumeOptimize(t *testing.T) {
	m := mock.New()
	m.Responder = func(_ ai.CompletionRequest) string {
		return `{"optimized_resume":{"summary":"ok"},"ats_score":91,"improvements":[],"missing_keywords":[]}`
	}
	r := New()
	r.Register("resume_optimization", ResumeOptimize(m, "test-model"))

	h, err := r.Get("resume_optimization")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"resume":      map[string]any{"summary": "before"},
		"target_role": "SRE",
	})
	res, err := h(context.Background(), Context{JobID: uuid.New(), UserID: uuid.New()}, payload)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res.Provider != "mock" {
		t.Fatalf("provider: %s", res.Provider)
	}
}
