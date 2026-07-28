package handler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/mock"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// The registry is how a job type reaches its handler. A missing registration
// means every job of that type dead-letters, so assert the wiring explicitly.
func TestRegistry_ResumeIntelligenceHandlersAreRegistered(t *testing.T) {
	m := mock.New()
	reg := New()
	reg.Register("resume_import", ResumeImport(m, "test"))
	reg.Register("resume_tailor", ResumeTailor(m, "test"))
	reg.Register("resume_analysis", ResumeAnalysis(m, "test"))

	for _, jt := range []string{"resume_import", "resume_tailor", "resume_analysis"} {
		if _, err := reg.Get(jt); err != nil {
			t.Errorf("job type %q has no handler: %v", jt, err)
		}
	}
	if _, err := reg.Get("nonexistent"); err == nil {
		t.Error("unknown job type should return an error")
	}
}

func analysisResume() resume.Resume {
	return resume.Resume{
		Header:     resume.Header{Name: "Ada", Email: "ada@example.com", Phone: "+254741697305"},
		Summary:    "Backend engineer building distributed systems on Kubernetes for five years.",
		Experience: []resume.Experience{{Company: "Stawi", Role: "Engineer", Start: "2022", End: "Present", Bullets: []string{"Designed gRPC APIs cutting latency 30%"}}},
		Education:  []resume.Education{{School: "Kibabii", Degree: "BSc"}},
		Skills:     []string{"Go", "Kubernetes", "PostgreSQL"},
	}
}

// ResumeAnalysis touches no database, so it can be driven end-to-end here.
func TestResumeAnalysis_ReturnsScoredOutput(t *testing.T) {
	m := mock.New()
	m.Responder = func(ai.CompletionRequest) string {
		b, _ := json.Marshal(map[string]any{
			"strengths":    []string{"Strong Kubernetes background"},
			"improvements": []string{"Quantify the gRPC bullet further"},
		})
		return string(b)
	}

	payload, _ := json.Marshal(map[string]any{
		"resume":          analysisResume(),
		"job_description": "Senior Backend Engineer: Go, Kubernetes, PostgreSQL.",
	})

	res, err := ResumeAnalysis(m, "test-model")(context.Background(), Context{}, payload)
	if err != nil {
		t.Fatalf("analysis: %v", err)
	}
	if res.Provider != "mock" || res.Model != "test-model" {
		t.Errorf("provider/model not recorded: %s/%s", res.Provider, res.Model)
	}

	raw, _ := json.Marshal(res.Output)
	var got struct {
		ATSScore  int `json:"atsScore"`
		Breakdown struct {
			Completeness int `json:"completeness"`
		} `json:"breakdown"`
		Strengths []string `json:"strengths"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if got.ATSScore <= 0 || got.ATSScore > 100 {
		t.Errorf("atsScore = %d, want 1–100", got.ATSScore)
	}
	if got.Breakdown.Completeness != 100 {
		t.Errorf("completeness = %d, want 100", got.Breakdown.Completeness)
	}
	if len(got.Strengths) == 0 {
		t.Error("qualitative output from the model was dropped")
	}
}

func TestResumeAnalysis_RejectsMalformedPayload(t *testing.T) {
	_, err := ResumeAnalysis(mock.New(), "test")(
		context.Background(), Context{}, json.RawMessage(`{"resume": "not an object"}`))
	if err == nil {
		t.Fatal("expected a decode error for a malformed payload")
	}
}

// ─── Import title selection ───────────────────────────────────────────

func TestImportTitle(t *testing.T) {
	cases := []struct {
		name     string
		r        resume.Resume
		filename string
		want     string
	}{
		{
			name: "name and current role",
			r: resume.Resume{
				Header:     resume.Header{Name: "Ada Lovelace"},
				Experience: []resume.Experience{{Role: "Backend Engineer"}},
			},
			want: "Ada Lovelace — Backend Engineer",
		},
		{
			name: "role only",
			r:    resume.Resume{Experience: []resume.Experience{{Role: "Data Engineer"}}},
			want: "Data Engineer",
		},
		{
			name: "name only",
			r:    resume.Resume{Header: resume.Header{Name: "Ada Lovelace"}},
			want: "Ada Lovelace — Résumé",
		},
		{
			name:     "falls back to filename",
			r:        resume.Resume{},
			filename: "my-cv.pdf",
			want:     "my-cv.pdf",
		},
		{
			name: "last resort",
			r:    resume.Resume{},
			want: "Imported résumé",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := importTitle(&c.r, c.filename); got != c.want {
				t.Errorf("importTitle = %q, want %q", got, c.want)
			}
		})
	}
}

// ─── Conversion helpers ───────────────────────────────────────────────

// The optimize engine speaks map[string]any. Round-tripping through it must
// not lose fields, or an optimization pass would silently drop résumé content.
func TestResumeMapRoundTrip(t *testing.T) {
	src := analysisResume()
	src.Certifications = []resume.Certification{{Name: "AWS CCP", Issuer: "AWS"}}
	src.Normalize()

	back, ok := resumeFromMap(toMap(src))
	if !ok {
		t.Fatal("round trip failed")
	}
	if back.Header.Name != src.Header.Name ||
		len(back.Experience) != len(src.Experience) ||
		len(back.Skills) != len(src.Skills) ||
		len(back.Certifications) != len(src.Certifications) {
		t.Errorf("round trip lost data:\nsrc:  %+v\nback: %+v", src, back)
	}
}

func TestResumeFromMap_RejectsEmptyAndInvalid(t *testing.T) {
	if _, ok := resumeFromMap(nil); ok {
		t.Error("nil map should not produce a résumé")
	}
	if _, ok := resumeFromMap(map[string]any{}); ok {
		t.Error("empty map should not produce a résumé")
	}
	if _, ok := resumeFromMap(map[string]any{"summary": ""}); ok {
		t.Error("a résumé with no content should be rejected")
	}
}

// withRendered must attach the standardized text without dropping structured
// fields, since clients read both from the same object.
func TestWithRendered_AttachesRenderingAndKeepsFields(t *testing.T) {
	r := analysisResume()
	r.Normalize()

	out := withRendered(map[string]any{"scoreAfter": 91, "changes": []string{"x"}}, r)

	rendered, ok := out["rendered"].(string)
	if !ok || rendered == "" {
		t.Fatalf("rendered text missing: %+v", out)
	}
	if !strings.Contains(rendered, "Work Experience") || !strings.Contains(rendered, "\n---\n") {
		t.Errorf("rendering is not in the standard format:\n%s", rendered)
	}
	if _, ok := out["scoreAfter"]; !ok {
		t.Error("structured fields were dropped")
	}
}

func TestNullIfEmpty(t *testing.T) {
	if v := nullIfEmpty(""); v != nil {
		t.Errorf("nullIfEmpty(\"\") = %v, want nil", v)
	}
	if v := nullIfEmpty("Stripe"); v != "Stripe" {
		t.Errorf("nullIfEmpty = %v, want the value", v)
	}
}
