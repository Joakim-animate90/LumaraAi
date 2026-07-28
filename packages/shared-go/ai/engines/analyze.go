package engines

import (
	"context"
	"fmt"
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ats"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// ─── Résumé analysis (ATS report) ─────────────────────────────────────

// AnalyzeInput asks for a report on a résumé, optionally against a specific
// job description.
type AnalyzeInput struct {
	Resume         resume.Resume `json:"resume"`
	JobDescription string        `json:"job_description,omitempty"`
	TargetRole     string        `json:"target_role,omitempty"`
}

// ScoredBy records which component produced the headline score.
type ScoredBy string

const (
	// ScoredByModel means the AI assessed the résumé holistically.
	ScoredByModel ScoredBy = "model"
	// ScoredByRules means the AI was unavailable or returned an unusable
	// score, so the deterministic analyzer's number was used instead.
	ScoredByRules ScoredBy = "rules"
)

// AnalyzeOutput is the ATS report. The scalar fields match the documented API
// response shape; the nested ones expose the mechanical detail behind them.
type AnalyzeOutput struct {
	ATSScore int `json:"atsScore"`
	// ScoredBy and ScoreRationale let the UI explain the number and let us
	// detect silent fallback to rules in production.
	ScoredBy       ScoredBy `json:"scoredBy"`
	ScoreRationale string   `json:"scoreRationale,omitempty"`

	MatchedKeywords []string `json:"matchedKeywords"`
	MissingKeywords []string `json:"missingKeywords"`

	// AI-supplied qualitative judgement.
	RecommendedSkills []string `json:"recommendedSkills"`
	Strengths         []string `json:"strengths"`
	Improvements      []string `json:"improvements"`
	SkillsGap         []string `json:"skillsGap"`
	Overall           string   `json:"overallRecommendation,omitempty"`

	// Deterministic detail, computed in Go and never by the model.
	SectionCompleteness ats.SectionCompleteness `json:"sectionCompleteness"`
	FormattingIssues    []ats.Issue             `json:"formattingIssues"`
	Breakdown           ats.ScoreBreakdown      `json:"breakdown"`
}

// analyzeSystem asks the model for both the score and the qualitative review.
//
// The model owns the headline number: it can weigh relevance and seniority fit
// in ways a keyword counter cannot. The deterministic analysis is still
// computed and passed in as evidence, and it remains the fallback whenever the
// model is unavailable or returns something out of range — so the endpoint
// always produces a score, and a provider outage degrades rather than fails.
const analyzeSystem = `You are LumaraAI's résumé review engine.

You receive a résumé, an optional job description, and a supporting mechanical
analysis from our system (keyword matches, section completeness, detected
formatting issues). Use that evidence to inform your judgement.

Produce an ATS compatibility score from 0-100. Judge:
- Keyword and skill alignment with the job description (the biggest factor when
  a job description is supplied).
- Seniority and scope fit for the target role.
- Completeness: are the standard sections present and substantive?
- Formatting: is it clean, parseable, single-column, free of graphics?
- Content quality: quantified, results-driven bullets with strong action verbs.

Scoring guidance — be honest and discriminating, not generous:
  90-100  exceptional fit; would pass nearly any ATS screen for this role
  75-89   strong; minor gaps
  60-74   viable but clearly missing several requirements
  40-59   weak fit; significant gaps
  0-39    poor fit or structurally broken

Rules:
- Be specific and actionable. "Add metrics to your bullets" is useless;
  "Quantify the Stawi payment-system bullet — how many transactions/day?" is
  useful.
- Recommend skills the candidate should ADD, clearly framed as gaps. Never
  imply they already have them.
- Never suggest the candidate fabricate experience, skills, or credentials.
- Ground every strength in something actually present in the résumé.

Return ONLY valid JSON:
{
  "atsScore": number,           // 0-100 integer
  "scoreRationale": str,        // one sentence explaining the number
  "recommendedSkills": [str],   // genuine gaps worth acquiring
  "strengths": [str],           // 3-5, each grounded in résumé content
  "improvements": [str],        // 3-6 concrete, actionable edits
  "skillsGap": [str],           // JD requirements the résumé does not evidence
  "overallRecommendation": str  // 1-2 sentences
}`

// AnalyzeResume produces the ATS report. The deterministic analysis is
// authoritative; the model only adds prose. If the AI call fails, the
// deterministic half is still returned — a partial report beats no report.
func AnalyzeResume(ctx context.Context, p ai.Provider, model string, in AnalyzeInput) (*AnalyzeOutput, error) {
	r := in.Resume
	r.Normalize()

	det := ats.Analyze(&r, in.JobDescription)
	out := &AnalyzeOutput{
		// Seeded with the deterministic score; the model overrides it below
		// when it returns a usable one.
		ATSScore:            det.ATSScore,
		ScoredBy:            ScoredByRules,
		MatchedKeywords:     nonNil(det.MatchedKeywords),
		MissingKeywords:     nonNil(det.MissingKeywords),
		SectionCompleteness: det.SectionCompleteness,
		FormattingIssues:    det.FormattingIssues,
		Breakdown:           det.Breakdown,
		RecommendedSkills:   []string{},
		Strengths:           []string{},
		Improvements:        []string{},
		SkillsGap:           []string{},
	}

	prompt := buildAnalyzePrompt(&r, in, det)
	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: analyzeSystem},
			{Role: ai.RoleUser, Content: prompt},
		},
		MaxTokens:   2048,
		Temperature: 0.3,
		JSONMode:    true,
	})
	if err != nil {
		// Provider unavailable: keep the deterministic score already in `out`
		// so the caller still gets a usable report.
		return out, nil
	}

	var qual struct {
		ATSScore          *float64 `json:"atsScore"`
		ScoreRationale    string   `json:"scoreRationale"`
		RecommendedSkills []string `json:"recommendedSkills"`
		Strengths         []string `json:"strengths"`
		Improvements      []string `json:"improvements"`
		SkillsGap         []string `json:"skillsGap"`
		Overall           string   `json:"overallRecommendation"`
	}
	if err := decodeJSON(resp.Content, &qual); err != nil {
		return out, nil // same rationale: degrade, don't fail
	}

	// The model owns the score, but only within a sane range. A missing or
	// out-of-bounds value falls back to the deterministic score rather than
	// surfacing a nonsense number — models do occasionally emit 0, 950, or a
	// fraction, and any of those would be visibly broken in the UI.
	if qual.ATSScore != nil {
		if s := int(*qual.ATSScore + 0.5); s >= 0 && s <= 100 {
			out.ATSScore = s
			out.ScoredBy = ScoredByModel
		}
	}
	out.ScoreRationale = qual.ScoreRationale

	out.RecommendedSkills = nonNil(qual.RecommendedSkills)
	out.Strengths = nonNil(qual.Strengths)
	out.Improvements = nonNil(qual.Improvements)
	out.SkillsGap = nonNil(qual.SkillsGap)
	out.Overall = qual.Overall
	return out, nil
}

func buildAnalyzePrompt(r *resume.Resume, in AnalyzeInput, det *ats.Analysis) string {
	var b strings.Builder
	b.WriteString("RÉSUMÉ:\n")
	b.WriteString(r.Render())

	if jd := strings.TrimSpace(in.JobDescription); jd != "" {
		b.WriteString("\n\nJOB DESCRIPTION:\n")
		b.WriteString(jd)
	}
	if in.TargetRole != "" {
		b.WriteString("\n\nTARGET ROLE: " + in.TargetRole)
	}

	fmt.Fprintf(&b, "\n\nDETERMINISTIC ATS ANALYSIS (ground truth):\n"+
		"- ATS score: %d/100 (keywords %d, completeness %d, formatting %d, content %d)\n",
		det.ATSScore, det.Breakdown.KeywordMatch, det.Breakdown.Completeness,
		det.Breakdown.Formatting, det.Breakdown.Content)

	if len(det.MatchedKeywords) > 0 {
		fmt.Fprintf(&b, "- Matched keywords: %s\n", strings.Join(det.MatchedKeywords, ", "))
	}
	if len(det.MissingKeywords) > 0 {
		fmt.Fprintf(&b, "- Missing keywords: %s\n", strings.Join(det.MissingKeywords, ", "))
	}
	if len(det.SectionCompleteness.Missing) > 0 {
		fmt.Fprintf(&b, "- Missing sections: %s\n", strings.Join(det.SectionCompleteness.Missing, ", "))
	}
	for _, i := range det.FormattingIssues {
		fmt.Fprintf(&b, "- Issue (%s): %s\n", i.Severity, i.Message)
	}
	return b.String()
}

// nonNil converts a nil slice to an empty one so JSON encodes [] rather than
// null. Clients iterate these fields directly.
func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
