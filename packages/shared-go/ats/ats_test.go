package ats

import (
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

func strongResume() *resume.Resume {
	r := &resume.Resume{
		Header: resume.Header{
			Name: "Ada Lovelace", Email: "ada@example.com",
			Phone: "+254 741 697305", Location: "Nairobi, Kenya",
		},
		Summary: "Backend engineer with 5 years building scalable microservices, " +
			"distributed systems, and cloud-native platforms on Kubernetes.",
		Experience: []resume.Experience{{
			Company: "Stawi", Role: "Backend Engineer", Start: "Mar 2022", End: "Present",
			Bullets: []string{
				"Designed REST and gRPC APIs improving retrieval speed by 15%",
				"Optimized CI/CD pipelines with Docker and Kubernetes, cutting releases by 2 days",
			},
		}},
		Education: []resume.Education{{School: "Kibabii University", Degree: "BSc", Field: "IT", Year: "2023"}},
		Skills:    []string{"Go", "Python", "Kubernetes", "Docker", "PostgreSQL", "gRPC", "AWS", "Terraform"},
	}
	r.Normalize()
	return r
}

// ─── Tokenization ─────────────────────────────────────────────────────

func TestTokenize_KeepsTechnicalPunctuation(t *testing.T) {
	got := TokenSet("We use Node.js, CI/CD, C++ and C# daily")
	for _, want := range []string{"node.js", "ci/cd", "c++", "c#"} {
		if !got[want] {
			t.Errorf("token %q missing from %v", want, keys(got))
		}
	}
}

func TestTokenize_DropsStopWordsAndNumbers(t *testing.T) {
	got := TokenSet("We are looking for a candidate with 5 years of experience")
	for _, bad := range []string{"we", "are", "looking", "for", "a", "candidate", "5", "years", "of", "experience"} {
		if got[bad] {
			t.Errorf("stop word/number %q was not filtered", bad)
		}
	}
}

func TestTokenize_CanonicalizesVariants(t *testing.T) {
	// A résumé saying NodeJS must match a JD saying Node.js.
	cases := map[string]string{
		"NodeJS": "node.js", "golang": "go", "Postgres": "postgresql",
		"K8s": "kubernetes", "CICD": "ci/cd", "RESTful": "rest", "ReactJS": "react",
	}
	for in, want := range cases {
		got := Tokenize(in)
		if len(got) != 1 || got[0] != want {
			t.Errorf("Tokenize(%q) = %v, want [%s]", in, got, want)
		}
	}
}

func TestPhrases_IncludesMultiWordSkills(t *testing.T) {
	p := Phrases("experience with machine learning pipelines")
	if !p["machine learning"] {
		t.Error("2-gram 'machine learning' not indexed")
	}
	if !p["machine learning pipelines"] {
		t.Error("3-gram not indexed")
	}
}

func TestTopKeywords_StableOrdering(t *testing.T) {
	text := "go go go kubernetes kubernetes docker"
	a := TopKeywords(text, 3)
	b := TopKeywords(text, 3)
	if len(a) != 3 || a[0] != "go" || a[1] != "kubernetes" || a[2] != "docker" {
		t.Fatalf("TopKeywords = %v, want frequency order", a)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("TopKeywords is not deterministic")
		}
	}
}

// ─── Scoring ──────────────────────────────────────────────────────────

func TestAnalyze_StrongResumeScoresWell(t *testing.T) {
	a := Analyze(strongResume(), "")
	if a.ATSScore < 60 {
		t.Errorf("strong résumé scored %d; breakdown %+v, issues %+v",
			a.ATSScore, a.Breakdown, a.FormattingIssues)
	}
	if a.SectionCompleteness.Score != 100 {
		t.Errorf("completeness = %d, want 100 (missing: %v)",
			a.SectionCompleteness.Score, a.SectionCompleteness.Missing)
	}
}

func TestAnalyze_EmptyResumeScoresLow(t *testing.T) {
	a := Analyze(&resume.Resume{}, "")
	if a.ATSScore > 25 {
		t.Errorf("empty résumé scored %d, expected very low", a.ATSScore)
	}
	if len(a.SectionCompleteness.Missing) != len(resume.RequiredSections) {
		t.Errorf("missing = %v, want every required section", a.SectionCompleteness.Missing)
	}
}

func TestAnalyze_ScoreIsDeterministic(t *testing.T) {
	r, jd := strongResume(), "Looking for a Go engineer with Kubernetes and PostgreSQL."
	first := Analyze(r, jd)
	for i := 0; i < 5; i++ {
		if got := Analyze(r, jd); got.ATSScore != first.ATSScore {
			t.Fatalf("score varies between runs: %d vs %d", got.ATSScore, first.ATSScore)
		}
	}
}

func TestAnalyze_ScoreAlwaysInRange(t *testing.T) {
	for _, r := range []*resume.Resume{{}, strongResume()} {
		for _, jd := range []string{"", "Go Kubernetes", "totally unrelated pastry chef role"} {
			a := Analyze(r, jd)
			if a.ATSScore < 0 || a.ATSScore > 100 {
				t.Errorf("score %d out of range", a.ATSScore)
			}
			for _, d := range []int{a.Breakdown.KeywordMatch, a.Breakdown.Completeness,
				a.Breakdown.Formatting, a.Breakdown.Content} {
				if d < 0 || d > 100 {
					t.Errorf("breakdown component %d out of range (%+v)", d, a.Breakdown)
				}
			}
		}
	}
}

// ─── Keyword matching against a JD ────────────────────────────────────

func TestAnalyze_MatchesAndMissesJDKeywords(t *testing.T) {
	jd := `We need a Senior Backend Engineer fluent in Go and Kubernetes,
	       with PostgreSQL experience. Familiarity with Kafka and Elasticsearch a plus.`
	a := Analyze(strongResume(), jd)

	if !contains(a.MatchedKeywords, "kubernetes") {
		t.Errorf("kubernetes should match; matched=%v", a.MatchedKeywords)
	}
	if !contains(a.MatchedKeywords, "postgresql") {
		t.Errorf("postgresql should match; matched=%v", a.MatchedKeywords)
	}
	// The résumé genuinely lacks these — they must be reported as gaps.
	if !contains(a.MissingKeywords, "kafka") {
		t.Errorf("kafka should be missing; missing=%v", a.MissingKeywords)
	}
	if contains(a.MatchedKeywords, "kafka") {
		t.Error("kafka must not be reported as matched — that would be a fabricated skill")
	}
}

func TestAnalyze_NoKeywordAppearsInBothLists(t *testing.T) {
	a := Analyze(strongResume(), "Go Kubernetes Kafka Rust PostgreSQL Terraform")
	for _, m := range a.MatchedKeywords {
		if contains(a.MissingKeywords, m) {
			t.Errorf("keyword %q reported as both matched and missing", m)
		}
	}
}

func TestAnalyze_IrrelevantJDLowersKeywordScore(t *testing.T) {
	r := strongResume()
	relevant := Analyze(r, "Go Kubernetes PostgreSQL Docker gRPC microservices")
	irrelevant := Analyze(r, "pastry baking sourdough patisserie chocolate tempering")
	if irrelevant.Breakdown.KeywordMatch >= relevant.Breakdown.KeywordMatch {
		t.Errorf("unrelated JD scored %d >= relevant JD %d",
			irrelevant.Breakdown.KeywordMatch, relevant.Breakdown.KeywordMatch)
	}
}

func TestAnalyze_WithoutJDReportsNoKeywordLists(t *testing.T) {
	a := Analyze(strongResume(), "")
	if len(a.MatchedKeywords) != 0 || len(a.MissingKeywords) != 0 {
		t.Error("without a JD there is nothing to match against; lists must be empty")
	}
	if a.Breakdown.KeywordMatch == 0 {
		t.Error("intrinsic keyword score should still be computed without a JD")
	}
}

// ─── Issue detection ──────────────────────────────────────────────────

func TestAnalyze_FlagsMissingContactDetails(t *testing.T) {
	r := strongResume()
	r.Header.Email = ""
	a := Analyze(r, "")
	if !hasIssue(a, "missing_email") {
		t.Errorf("missing email not flagged; issues=%+v", a.FormattingIssues)
	}
	if sev := issueSeverity(a, "missing_email"); sev != SeverityHigh {
		t.Errorf("missing email severity = %q, want high", sev)
	}
}

func TestAnalyze_FlagsMalformedEmail(t *testing.T) {
	r := strongResume()
	r.Header.Email = "not-an-email"
	if a := Analyze(r, ""); !hasIssue(a, "invalid_email") {
		t.Error("malformed email not flagged")
	}
}

func TestAnalyze_FlagsWeakVerbs(t *testing.T) {
	r := strongResume()
	r.Experience[0].Bullets = []string{"Worked on APIs"}
	if a := Analyze(r, ""); !hasIssue(a, "weak_verb") {
		t.Error("weak opening verb not flagged")
	}
}

func TestAnalyze_StrongBulletsNotFlaggedAsWeak(t *testing.T) {
	if a := Analyze(strongResume(), ""); hasIssue(a, "weak_verb") {
		t.Errorf("strong bullets incorrectly flagged: %+v", a.FormattingIssues)
	}
}

func TestAnalyze_FlagsMissingDates(t *testing.T) {
	r := strongResume()
	r.Experience[0].Start, r.Experience[0].End = "", ""
	if a := Analyze(r, ""); !hasIssue(a, "missing_dates") {
		t.Error("missing employment dates not flagged")
	}
}

func TestContentQuality_RewardsQuantifiedBullets(t *testing.T) {
	quantified := strongResume() // bullets contain 15% and 2 days

	vague := strongResume()
	vague.Experience[0].Bullets = []string{"Worked on things", "Helped the team"}

	hi := Analyze(quantified, "").Breakdown.Content
	lo := Analyze(vague, "").Breakdown.Content
	if hi <= lo {
		t.Errorf("quantified bullets scored %d, vague scored %d — expected higher", hi, lo)
	}
}

// ─── helpers ──────────────────────────────────────────────────────────

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func hasIssue(a *Analysis, code string) bool {
	for _, i := range a.FormattingIssues {
		if i.Code == code {
			return true
		}
	}
	return false
}

func issueSeverity(a *Analysis, code string) Severity {
	for _, i := range a.FormattingIssues {
		if i.Code == code {
			return i.Severity
		}
	}
	return ""
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
