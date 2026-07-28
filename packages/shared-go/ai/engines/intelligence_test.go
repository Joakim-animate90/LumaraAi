package engines

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/mock"
	"github.com/lumara-ai/lumara/packages/shared-go/docparse"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// respondWith returns a mock provider that replies with a fixed JSON payload.
func respondWith(v any) *mock.Provider {
	m := mock.New()
	m.Responder = func(ai.CompletionRequest) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	return m
}

// ─── Extraction ───────────────────────────────────────────────────────

func TestExtractResume_NormalizesAndStampsProvenance(t *testing.T) {
	m := respondWith(map[string]any{
		"resume": map[string]any{
			"header": map[string]any{"name": "Ada  Lovelace", "email": "ada@example.com"},
			"experience": []map[string]any{
				// Deliberately out of order — extraction must return newest first.
				{"company": "Old Co", "role": "Junior", "start": "2015", "end": "2018",
					"responsibilities": []string{"Wrote code"}},
				{"company": "New Co", "role": "Senior", "start": "2020", "end": "Present",
					"responsibilities": []string{"Led design"}, "achievements": []string{"Cut latency 40%"}},
			},
			"skills": []string{"Go", "go", "Python"},
		},
	})

	out, err := ExtractResume(context.Background(), m, "test", ExtractInput{
		Text: "irrelevant, the mock decides", SourceFile: "cv.pdf", Pages: 2, OCRUsed: true,
	})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}

	if got := out.Resume.Experience[0].Company; got != "New Co" {
		t.Errorf("experience not reverse-chronological, first = %q", got)
	}
	// Responsibilities + achievements must be merged into the render-ready field.
	if len(out.Resume.Experience[0].Bullets) != 2 {
		t.Errorf("bullets = %v, want merged responsibilities+achievements",
			out.Resume.Experience[0].Bullets)
	}
	if len(out.Resume.Skills) != 2 {
		t.Errorf("skills = %v, want case-insensitive dedupe", out.Resume.Skills)
	}
	if out.Resume.Header.Name != "Ada Lovelace" {
		t.Errorf("name = %q, want collapsed whitespace", out.Resume.Header.Name)
	}

	if out.Resume.Meta == nil {
		t.Fatal("provenance metadata not stamped")
	}
	if out.Resume.Meta.SourceFile != "cv.pdf" || out.Resume.Meta.Pages != 2 || !out.Resume.Meta.OCRUsed {
		t.Errorf("provenance wrong: %+v", out.Resume.Meta)
	}
}

func TestExtractResume_RejectsEmptyInput(t *testing.T) {
	if _, err := ExtractResume(context.Background(), respondWith(map[string]any{}), "test",
		ExtractInput{Text: "   "}); err == nil {
		t.Fatal("expected an error for empty document text")
	}
}

func TestExtractResume_RejectsEmptyExtraction(t *testing.T) {
	// A model that returns nothing usable must surface an error rather than
	// silently persisting a blank résumé.
	m := respondWith(map[string]any{"resume": map[string]any{}})
	if _, err := ExtractResume(context.Background(), m, "test", ExtractInput{Text: "some text"}); err == nil {
		t.Fatal("expected an error when no résumé content was recovered")
	}
}

func TestExtractResume_BadJSONIsAnError(t *testing.T) {
	m := mock.New()
	m.Responder = func(ai.CompletionRequest) string { return "I'm afraid I can't do that" }
	if _, err := ExtractResume(context.Background(), m, "test", ExtractInput{Text: "x"}); err == nil {
		t.Fatal("expected a parse error")
	}
}

// Providers sometimes wrap JSON in a markdown fence despite JSON mode.
func TestDecodeJSON_ToleratesProviderQuirks(t *testing.T) {
	want := `{"a":1}`
	cases := []string{
		want,
		"```json\n" + want + "\n```",
		"```\n" + want + "\n```",
		"Here you go:\n" + want,
	}
	for _, c := range cases {
		var got struct {
			A int `json:"a"`
		}
		if err := decodeJSON(c, &got); err != nil {
			t.Errorf("decodeJSON(%q) failed: %v", c, err)
			continue
		}
		if got.A != 1 {
			t.Errorf("decodeJSON(%q) = %+v", c, got)
		}
	}
	var sink map[string]any
	if err := decodeJSON("not json at all", &sink); err == nil {
		t.Error("expected an error for non-JSON content")
	}
}

// ─── Analysis ─────────────────────────────────────────────────────────

func analysisFixture() resume.Resume {
	r := resume.Resume{
		Header:     resume.Header{Name: "Ada", Email: "ada@example.com", Phone: "+254741697305"},
		Summary:    "Backend engineer with five years building distributed systems on Kubernetes.",
		Experience: []resume.Experience{{Company: "Stawi", Role: "Engineer", Start: "2022", End: "Present", Bullets: []string{"Designed gRPC APIs cutting latency 30%"}}},
		Education:  []resume.Education{{School: "Kibabii", Degree: "BSc"}},
		Skills:     []string{"Go", "Kubernetes", "PostgreSQL", "Docker", "gRPC"},
	}
	r.Normalize()
	return r
}

func TestAnalyzeResume_ModelOwnsTheScore(t *testing.T) {
	m := respondWith(map[string]any{
		"atsScore":       78,
		"scoreRationale": "Strong stack alignment, missing Kafka",
		"strengths":      []string{"Strong Kubernetes background"},
		"improvements":   []string{"Quantify more bullets"},
	})

	out, err := AnalyzeResume(context.Background(), m, "test",
		AnalyzeInput{Resume: analysisFixture(), JobDescription: "Go Kubernetes PostgreSQL"})
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if out.ATSScore != 78 {
		t.Errorf("ATSScore = %d, want the model's 78", out.ATSScore)
	}
	if out.ScoredBy != ScoredByModel {
		t.Errorf("ScoredBy = %q, want %q", out.ScoredBy, ScoredByModel)
	}
	if out.ScoreRationale == "" {
		t.Error("score rationale was dropped")
	}
	if len(out.Strengths) == 0 {
		t.Error("qualitative strengths from the model were dropped")
	}
}

// A model that returns a nonsense score must not put it in front of a user.
func TestAnalyzeResume_RejectsOutOfRangeModelScore(t *testing.T) {
	for _, bogus := range []any{-5, 950, 1000} {
		m := respondWith(map[string]any{"atsScore": bogus})
		out, err := AnalyzeResume(context.Background(), m, "test",
			AnalyzeInput{Resume: analysisFixture(), JobDescription: "Go"})
		if err != nil {
			t.Fatalf("analyze: %v", err)
		}
		if out.ATSScore < 0 || out.ATSScore > 100 {
			t.Errorf("out-of-range model score %v leaked through as %d", bogus, out.ATSScore)
		}
		if out.ScoredBy != ScoredByRules {
			t.Errorf("ScoredBy = %q, want fallback to %q for score %v", out.ScoredBy, ScoredByRules, bogus)
		}
	}
}

// An omitted score falls back rather than reporting zero.
func TestAnalyzeResume_MissingModelScoreFallsBackToRules(t *testing.T) {
	m := respondWith(map[string]any{"strengths": []string{"Relevant stack"}})

	out, err := AnalyzeResume(context.Background(), m, "test",
		AnalyzeInput{Resume: analysisFixture(), JobDescription: "Go Kubernetes"})
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if out.ATSScore <= 0 {
		t.Errorf("ATSScore = %d, want the deterministic fallback", out.ATSScore)
	}
	if out.ScoredBy != ScoredByRules {
		t.Errorf("ScoredBy = %q, want %q", out.ScoredBy, ScoredByRules)
	}
}

func TestAnalyzeResume_DegradesGracefullyWhenAIFails(t *testing.T) {
	m := mock.New()
	m.Responder = nil // Complete returns an error

	out, err := AnalyzeResume(context.Background(), m, "test",
		AnalyzeInput{Resume: analysisFixture(), JobDescription: "Go Kubernetes"})
	if err != nil {
		t.Fatalf("analysis should degrade, not fail: %v", err)
	}
	if out.ATSScore <= 0 {
		t.Error("deterministic score should still be present when the AI call fails")
	}
	if out.ScoredBy != ScoredByRules {
		t.Errorf("ScoredBy = %q, want %q when the provider is down", out.ScoredBy, ScoredByRules)
	}
	if out.Strengths == nil || out.Improvements == nil {
		t.Error("qualitative slices must be non-nil so JSON encodes [] not null")
	}
	// The mechanical evidence must survive a provider outage.
	if out.SectionCompleteness.Score != 100 {
		t.Errorf("completeness = %d, want 100 from the deterministic analyzer",
			out.SectionCompleteness.Score)
	}
}

func TestAnalyzeResume_EmptySlicesEncodeAsArrays(t *testing.T) {
	m := respondWith(map[string]any{})
	out, err := AnalyzeResume(context.Background(), m, "test", AnalyzeInput{Resume: analysisFixture()})
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	b, _ := json.Marshal(out)
	for _, field := range []string{
		`"matchedKeywords":[]`, `"missingKeywords":[]`,
		`"recommendedSkills":[]`, `"strengths":[]`,
	} {
		if !strings.Contains(string(b), field) {
			t.Errorf("expected %s in encoded output: %s", field, b)
		}
	}
}

// ─── Tailoring ────────────────────────────────────────────────────────

const testJD = `Senior Backend Engineer. Required: Go, Kubernetes, PostgreSQL.
Preferred: Kafka, Terraform. You will design distributed microservices.`

// tailorResponder answers both calls the tailor pipeline makes (JD parse, then
// tailoring), and the analysis call, by inspecting the system prompt.
func tailorResponder(tailored resume.Resume) func(ai.CompletionRequest) string {
	return func(req ai.CompletionRequest) string {
		system := ""
		if len(req.Messages) > 0 {
			system = req.Messages[0].Content
		}
		switch {
		case strings.Contains(system, "job-description parser"):
			b, _ := json.Marshal(JobRequirements{
				Title: "Senior Backend Engineer", SeniorityLevel: "senior",
				RequiredSkills: []string{"Go", "Kubernetes", "PostgreSQL"},
			})
			return string(b)
		case strings.Contains(system, "tailoring engine"):
			b, _ := json.Marshal(map[string]any{
				"resume":  tailored,
				"changes": []ResumeChange{{Section: "summary", Before: "x", After: "y", Why: "targeting"}},
			})
			return string(b)
		default: // review engine
			b, _ := json.Marshal(map[string]any{"strengths": []string{"Relevant stack"}})
			return string(b)
		}
	}
}

func TestTailorResume_ProducesScoresAndPreservesFacts(t *testing.T) {
	src := sourceResume()

	tailored := *sourceResume()
	tailored.Summary = "Senior backend engineer specializing in distributed microservices."

	m := mock.New()
	m.Responder = tailorResponder(tailored)

	out, err := TailorResume(context.Background(), m, "test", TailorInput{
		Resume: *src, JobDescription: testJD, TargetRole: "Senior Backend Engineer",
	})
	if err != nil {
		t.Fatalf("tailor: %v", err)
	}
	if out.Analysis == nil {
		t.Fatal("tailoring must return an analysis")
	}
	if out.ScoreAfter != out.Analysis.ATSScore {
		t.Errorf("ScoreAfter %d disagrees with analysis %d", out.ScoreAfter, out.Analysis.ATSScore)
	}
	if out.Requirements == nil || out.Requirements.SeniorityLevel != "senior" {
		t.Errorf("parsed requirements missing: %+v", out.Requirements)
	}
	if out.Fabrications != nil {
		t.Errorf("clean tailoring reported fabrications: %+v", out.Fabrications)
	}
	if len(out.Resume.Experience) != len(src.Experience) {
		t.Errorf("roles lost during tailoring: %d, want %d",
			len(out.Resume.Experience), len(src.Experience))
	}
}

// The critical safety test: even when the model fabricates, the user must
// receive a truthful résumé.
func TestTailorResume_StripsFabricatedFactsFromModelOutput(t *testing.T) {
	src := sourceResume()

	cheating := *sourceResume()
	cheating.Experience = append(cheating.Experience, resume.Experience{
		Company: "Google", Role: "Staff Engineer", Start: "2019", End: "2021",
		Bullets: []string{"Scaled Kubernetes to 10k nodes"},
	})
	cheating.Certifications = append(cheating.Certifications,
		resume.Certification{Name: "Certified Kubernetes Administrator"})

	m := mock.New()
	m.Responder = tailorResponder(cheating)

	out, err := TailorResume(context.Background(), m, "test",
		TailorInput{Resume: *src, JobDescription: testJD})
	if err != nil {
		t.Fatalf("tailor: %v", err)
	}

	if out.Fabrications == nil {
		t.Fatal("fabrication was not reported to the caller")
	}
	for _, e := range out.Resume.Experience {
		if e.Company == "Google" {
			t.Error("fabricated employer reached the user")
		}
	}
	for _, c := range out.Resume.Certifications {
		if strings.Contains(c.Name, "Kubernetes Administrator") {
			t.Error("fabricated certification reached the user")
		}
	}
}

func TestTailorResume_RequiresJobDescription(t *testing.T) {
	m := mock.New()
	m.Responder = tailorResponder(*sourceResume())
	_, err := TailorResume(context.Background(), m, "test",
		TailorInput{Resume: *sourceResume(), JobDescription: "  "})
	if err == nil {
		t.Fatal("expected an error when the job description is empty")
	}
}

func TestTailorResume_RejectsEmptyResume(t *testing.T) {
	m := mock.New()
	m.Responder = tailorResponder(*sourceResume())
	_, err := TailorResume(context.Background(), m, "test",
		TailorInput{Resume: resume.Resume{}, JobDescription: testJD})
	if err == nil {
		t.Fatal("expected an error for an empty résumé")
	}
}

func TestParseJobDescription_RejectsEmpty(t *testing.T) {
	if _, err := ParseJobDescription(context.Background(), respondWith(JobRequirements{}), "test", " "); err == nil {
		t.Fatal("expected an error for an empty job description")
	}
}

// ─── End-to-end: real PDF → text → structure → analysis ───────────────

// This exercises the whole ingest pipeline with only the AI call mocked,
// proving the packages compose: docparse → engines → resume → ats.
func TestEndToEnd_PDFToAnalyzedResume(t *testing.T) {
	path := filepath.Join("..", "..", "docparse", "testdata", "sample-resume.pdf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture unavailable: %v", err)
	}

	doc, err := docparse.NewParser().Parse(context.Background(), data, "sample-resume.pdf")
	if err != nil {
		t.Fatalf("parse pdf: %v", err)
	}

	// The mock stands in for the model, but it is fed the genuinely extracted
	// text — so a regression in extraction still fails this test.
	if !strings.Contains(doc.Text, "AWS") || !strings.Contains(doc.Text, "Kubernetes") {
		t.Fatalf("extraction lost key skills:\n%s", doc.Text)
	}

	m := respondWith(map[string]any{
		"resume": map[string]any{
			"header": map[string]any{
				"name": "Joakim Bwire Ngeso", "email": "joakimbwire23@gmail.com",
				"phone": "+254741697305", "location": "Nairobi, Kenya",
			},
			"summary": "Backend Software Engineer with 5+ years designing scalable microservices.",
			"experience": []map[string]any{
				{"company": "Stawi", "role": "Backend Engineer", "start": "Mar 2024", "end": "Present",
					"achievements": []string{"Accelerated transaction updates by 25% via event-driven payments"}},
			},
			"education": []map[string]any{{"school": "Kibabii University", "degree": "BSc", "year": "2023"}},
			"skills":    []string{"Python", "Go", "AWS", "Docker", "Kubernetes", "PostgreSQL"},
		},
	})

	extracted, err := ExtractResume(context.Background(), m, "test", ExtractInput{
		Text: doc.Text, SourceFile: doc.Filename, Pages: doc.Pages, OCRUsed: doc.OCRUsed,
	})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}

	analysis, err := AnalyzeResume(context.Background(), respondWith(map[string]any{}), "test",
		AnalyzeInput{Resume: extracted.Resume, JobDescription: testJD})
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if analysis.ATSScore <= 0 {
		t.Errorf("end-to-end score = %d, expected a positive score", analysis.ATSScore)
	}
	if len(analysis.SectionCompleteness.Missing) > 0 {
		t.Errorf("complete résumé reported missing sections: %v", analysis.SectionCompleteness.Missing)
	}
	// The rendered output must follow the one supported layout.
	rendered := extracted.Resume.Render()
	for _, section := range []string{"Contact Information", "Professional Summary", "Work Experience"} {
		if !strings.Contains(rendered, section) {
			t.Errorf("rendered résumé missing %q section:\n%s", section, rendered)
		}
	}
	if !strings.Contains(rendered, "\n---\n") {
		t.Errorf("rendered résumé missing horizontal rules:\n%s", rendered)
	}
}
