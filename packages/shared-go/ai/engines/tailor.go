package engines

import (
	"context"
	"fmt"
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ats"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// ─── Job-description parsing ──────────────────────────────────────────

// JobRequirements is the structured view of a job description.
type JobRequirements struct {
	Title            string   `json:"title,omitempty"`
	SeniorityLevel   string   `json:"seniority_level,omitempty"`
	RequiredSkills   []string `json:"required_skills,omitempty"`
	PreferredSkills  []string `json:"preferred_skills,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
	Technologies     []string `json:"technologies,omitempty"`
	IndustryKeywords []string `json:"industry_keywords,omitempty"`
}

const parseJDSystem = `You are LumaraAI's job-description parser.

Extract the hiring signal from a job posting. Copy terminology exactly as the
posting writes it — downstream keyword matching depends on the exact wording.

Ignore boilerplate: company mission statements, benefits, EEO notices, and
application instructions carry no matching signal.

Distinguish carefully:
- required_skills: stated as required/must-have.
- preferred_skills: stated as nice-to-have/bonus/plus.

seniority_level must be one of: junior, mid, senior, staff, principal, lead,
manager, director. Infer from title and years of experience requested.

Return ONLY valid JSON:
{
  "title": str,
  "seniority_level": str,
  "required_skills": [str],
  "preferred_skills": [str],
  "responsibilities": [str],
  "technologies": [str],
  "industry_keywords": [str]
}`

const maxJDChars = 30000

// ParseJobDescription structures a raw posting.
func ParseJobDescription(ctx context.Context, p ai.Provider, model string, jd string) (*JobRequirements, error) {
	jd = strings.TrimSpace(jd)
	if jd == "" {
		return nil, fmt.Errorf("parse job description: empty input")
	}
	if len(jd) > maxJDChars {
		jd = jd[:maxJDChars]
	}

	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: parseJDSystem},
			{Role: ai.RoleUser, Content: jd},
		},
		MaxTokens:   2048,
		Temperature: 0.1,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}
	var out JobRequirements
	if err := decodeJSON(resp.Content, &out); err != nil {
		return nil, fmt.Errorf("job description parse: %w", err)
	}
	return &out, nil
}

// ─── Résumé tailoring ─────────────────────────────────────────────────

// TailorInput tailors an existing résumé to a specific posting.
type TailorInput struct {
	Resume         resume.Resume `json:"resume"`
	JobDescription string        `json:"job_description"`
	TargetRole     string        `json:"target_role,omitempty"`
	TargetCompany  string        `json:"target_company,omitempty"`
}

// TailorOutput carries the tailored résumé plus before/after analysis.
type TailorOutput struct {
	Resume       resume.Resume    `json:"resume"`
	Requirements *JobRequirements `json:"requirements,omitempty"`
	Analysis     *AnalyzeOutput   `json:"analysis"`
	Changes      []ResumeChange   `json:"changes"`

	// ScoreBefore lets the UI show the improvement the tailoring achieved.
	ScoreBefore int `json:"scoreBefore"`
	ScoreAfter  int `json:"scoreAfter"`

	// Fabrications records anything the guard had to strip. Empty in the normal
	// case; non-empty means the model tried to invent facts and we removed them.
	Fabrications *FabricationReport `json:"fabrications,omitempty"`
}

const tailorSystem = `You are LumaraAI's résumé tailoring engine.

You rewrite a résumé to match a specific job description while remaining
strictly truthful. The candidate will be interviewed on every word.

WHAT YOU MAY DO:
- Rewrite the professional summary to target this specific role.
- Reorder skills so the most relevant to the posting come first.
- Reorder and re-emphasize bullet points within each role.
- Rewrite bullets using the posting's terminology WHERE THE CANDIDATE'S ACTUAL
  EXPERIENCE SUPPORTS IT. If the résumé says "built REST APIs" and the posting
  says "microservice APIs", "Built microservice REST APIs" is fine. If the
  posting wants Kubernetes and the résumé never mentions it, you may NOT add it.
- Strengthen weak verbs and surface metrics ALREADY PRESENT in the résumé.
- Drop bullets that are irrelevant to this posting (do not delete whole roles).

WHAT YOU MUST NEVER DO:
- Invent or imply skills, technologies, certifications, employers, job titles,
  dates, schools, degrees, projects, metrics, or achievements.
- Move a technology from the job description into the résumé unless the résumé
  already evidences it.
- Change employment dates, company names, job titles, or school names. Copy
  these EXACTLY as given.
- Inflate scope ("led a team" when the résumé says "worked with a team").
- Invent numbers. If a bullet has no metric, rewrite it without one.

FORMAT: keep the reverse-chronological structure. Every role in the input must
appear in the output with its company, role, start, and end copied verbatim.

Return ONLY valid JSON:
{
  "resume": { ...same schema as the input résumé... },
  "changes": [{"section": str, "before": str, "after": str, "why": str}]
}`

// TailorResume rewrites a résumé for a posting, then verifies the result.
//
// The pipeline is: parse the posting → tailor → strip any fabrication →
// re-analyze. The guard runs before analysis so the reported score describes
// the résumé the user actually receives.
func TailorResume(ctx context.Context, p ai.Provider, model string, in TailorInput) (*TailorOutput, error) {
	src := in.Resume
	src.Normalize()
	if src.IsEmpty() {
		return nil, fmt.Errorf("tailor: résumé is empty")
	}
	if strings.TrimSpace(in.JobDescription) == "" {
		return nil, fmt.Errorf("tailor: job description is required")
	}

	before := ats.Analyze(&src, in.JobDescription)

	// Structuring the posting first gives the tailoring step explicit targets
	// and gives the caller a reusable breakdown. A failure here is not fatal —
	// the raw posting text is still enough to tailor against.
	reqs, err := ParseJobDescription(ctx, p, model, in.JobDescription)
	if err != nil {
		reqs = nil
	}

	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: tailorSystem},
			{Role: ai.RoleUser, Content: buildTailorPrompt(&src, in, reqs, before)},
		},
		MaxTokens:   8192,
		Temperature: 0.35,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}

	var raw struct {
		Resume  resume.Resume  `json:"resume"`
		Changes []ResumeChange `json:"changes"`
	}
	if err := decodeJSON(resp.Content, &raw); err != nil {
		return nil, fmt.Errorf("tailor parse: %w", err)
	}
	raw.Resume.Normalize()
	if raw.Resume.IsEmpty() {
		return nil, fmt.Errorf("tailor: model returned an empty résumé")
	}

	// Verify rather than trust: strip anything invented before it reaches the
	// user, and keep the source's provenance.
	cleaned, report := StripFabrications(&src, &raw.Resume)
	cleaned.Meta = src.Meta

	analysis, err := AnalyzeResume(ctx, p, model, AnalyzeInput{
		Resume:         *cleaned,
		JobDescription: in.JobDescription,
		TargetRole:     in.TargetRole,
	})
	if err != nil {
		return nil, err
	}

	out := &TailorOutput{
		Resume:       *cleaned,
		Requirements: reqs,
		Analysis:     analysis,
		Changes:      raw.Changes,
		ScoreBefore:  before.ATSScore,
		ScoreAfter:   analysis.ATSScore,
	}
	if !report.Clean() {
		out.Fabrications = &report
	}
	return out, nil
}

func buildTailorPrompt(src *resume.Resume, in TailorInput, reqs *JobRequirements, before *ats.Analysis) string {
	var b strings.Builder

	b.WriteString("CURRENT RÉSUMÉ (JSON):\n")
	b.WriteString(mustJSONString(src))

	b.WriteString("\n\nJOB DESCRIPTION:\n")
	b.WriteString(in.JobDescription)

	if in.TargetRole != "" {
		b.WriteString("\n\nTARGET ROLE: " + in.TargetRole)
	}
	if in.TargetCompany != "" {
		b.WriteString("\nTARGET COMPANY: " + in.TargetCompany)
	}

	if reqs != nil {
		b.WriteString("\n\nPARSED REQUIREMENTS:\n")
		if len(reqs.RequiredSkills) > 0 {
			b.WriteString("- Required: " + strings.Join(reqs.RequiredSkills, ", ") + "\n")
		}
		if len(reqs.PreferredSkills) > 0 {
			b.WriteString("- Preferred: " + strings.Join(reqs.PreferredSkills, ", ") + "\n")
		}
		if len(reqs.Technologies) > 0 {
			b.WriteString("- Technologies: " + strings.Join(reqs.Technologies, ", ") + "\n")
		}
		if reqs.SeniorityLevel != "" {
			b.WriteString("- Seniority: " + reqs.SeniorityLevel + "\n")
		}
	}

	if len(before.MissingKeywords) > 0 {
		b.WriteString("\nKEYWORDS THE RÉSUMÉ CURRENTLY LACKS: " +
			strings.Join(before.MissingKeywords, ", ") +
			"\nIncorporate ONLY those the candidate's existing experience genuinely supports. " +
			"Leave the rest out — they are real gaps, not wording problems.\n")
	}
	return b.String()
}

func mustJSONString(v any) string {
	b, err := jsonMarshalIndent(v)
	if err != nil {
		return "{}"
	}
	return b
}
