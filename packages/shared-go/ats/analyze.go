package ats

import (
	"regexp"
	"sort"
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// Analysis is the deterministic ATS report returned to the client. Field names
// match the documented API response.
type Analysis struct {
	ATSScore int `json:"atsScore"`

	MatchedKeywords []string `json:"matchedKeywords"`
	MissingKeywords []string `json:"missingKeywords"`

	SectionCompleteness SectionCompleteness `json:"sectionCompleteness"`
	FormattingIssues    []Issue             `json:"formattingIssues"`

	// Breakdown exposes how the score was computed so the UI can explain it
	// and so a regression in one dimension is visible rather than hidden in
	// an aggregate.
	Breakdown ScoreBreakdown `json:"breakdown"`
}

// ScoreBreakdown records each weighted component, 0–100 before weighting.
type ScoreBreakdown struct {
	KeywordMatch int `json:"keywordMatch"`
	Completeness int `json:"completeness"`
	Formatting   int `json:"formatting"`
	Content      int `json:"contentQuality"`
}

// SectionCompleteness reports which canonical sections are present.
type SectionCompleteness struct {
	Present []string `json:"present"`
	Missing []string `json:"missing"`
	Score   int      `json:"score"`
}

// Severity ranks a formatting problem.
type Severity string

const (
	SeverityHigh   Severity = "high"
	SeverityMedium Severity = "medium"
	SeverityLow    Severity = "low"
)

// Issue is a single machine-detected formatting or content problem.
type Issue struct {
	Code     string   `json:"code"`
	Message  string   `json:"message"`
	Severity Severity `json:"severity"`
	Section  string   `json:"section,omitempty"`
}

// Score weights. They sum to 100. Keyword match dominates because it is what
// an ATS actually filters on; the rest guard against résumés that keyword-stuff
// but are structurally unusable.
const (
	weightKeyword      = 45
	weightCompleteness = 25
	weightFormatting   = 15
	weightContent      = 15
)

// Analyze scores a résumé. jobDescription is optional: without it the keyword
// dimension falls back to an intrinsic assessment of keyword richness, so a
// score is always meaningful.
func Analyze(r *resume.Resume, jobDescription string) *Analysis {
	text := r.Render()

	a := &Analysis{}
	a.SectionCompleteness = completeness(r)
	a.FormattingIssues = detectIssues(r, text)

	kwScore, matched, missing := keywordDimension(text, jobDescription)
	a.MatchedKeywords, a.MissingKeywords = matched, missing

	fmtScore := formattingScore(a.FormattingIssues)
	contentScore := contentQuality(r)

	a.Breakdown = ScoreBreakdown{
		KeywordMatch: kwScore,
		Completeness: a.SectionCompleteness.Score,
		Formatting:   fmtScore,
		Content:      contentScore,
	}
	a.ATSScore = weighted(a.Breakdown)
	return a
}

func weighted(b ScoreBreakdown) int {
	total := b.KeywordMatch*weightKeyword +
		b.Completeness*weightCompleteness +
		b.Formatting*weightFormatting +
		b.Content*weightContent
	return clamp(total/100, 0, 100)
}

// ─── Keyword dimension ────────────────────────────────────────────────

// jdKeywordLimit caps how many job-description keywords we score against.
// Beyond the top ~40 the tail is noise, and reporting 200 "missing keywords"
// is useless advice.
const jdKeywordLimit = 40

func keywordDimension(resumeText, jd string) (score int, matched, missing []string) {
	if strings.TrimSpace(jd) == "" {
		// No JD: judge intrinsic keyword density instead of inventing a match.
		return intrinsicKeywordScore(resumeText), nil, nil
	}

	want := TopKeywords(jd, jdKeywordLimit)
	if len(want) == 0 {
		return intrinsicKeywordScore(resumeText), nil, nil
	}

	// Match against phrases so multi-word requirements resolve correctly.
	have := Phrases(resumeText)
	for _, k := range want {
		if have[k] {
			matched = append(matched, k)
			continue
		}
		missing = append(missing, k)
	}
	sort.Strings(matched)
	sort.Strings(missing)

	score = clamp(len(matched)*100/len(want), 0, 100)
	return score, matched, missing
}

// intrinsicKeywordScore rates keyword richness without a job description.
// A résumé with a healthy spread of distinct technical terms scores well.
func intrinsicKeywordScore(text string) int {
	distinct := len(TokenSet(text))
	switch {
	case distinct >= 120:
		return 100
	case distinct <= 10:
		return 10
	default:
		// Linear between the anchors.
		return clamp((distinct-10)*100/110, 0, 100)
	}
}

// ─── Completeness dimension ───────────────────────────────────────────

func completeness(r *resume.Resume) SectionCompleteness {
	var present, missing []string
	for _, s := range resume.RequiredSections {
		if r.Has(s) {
			present = append(present, string(s))
			continue
		}
		missing = append(missing, string(s))
	}
	// Optional sections add signal but are not required, so they only appear
	// in Present and never penalize the score.
	for _, s := range resume.OptionalSections {
		if r.Has(s) {
			present = append(present, string(s))
		}
	}
	score := clamp(
		(len(resume.RequiredSections)-len(missing))*100/len(resume.RequiredSections), 0, 100)
	return SectionCompleteness{Present: present, Missing: missing, Score: score}
}

// ─── Formatting dimension ─────────────────────────────────────────────

var (
	emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[A-Za-z]{2,}$`)
	// At least 7 digits, allowing the usual separators and country code.
	phoneRe  = regexp.MustCompile(`^\+?[\d\s().-]{7,}$`)
	metricRe = regexp.MustCompile(`\d`)
)

// weakVerbs open a bullet without conveying impact. Rewriting these is the
// single highest-yield résumé edit, so we flag them explicitly.
var weakVerbs = map[string]bool{
	"worked": true, "helped": true, "assisted": true, "responsible": true,
	"handled": true, "involved": true, "participated": true, "supported": true,
	"did": true, "made": true, "used": true, "tasked": true, "duties": true,
}

func detectIssues(r *resume.Resume, text string) []Issue {
	var issues []Issue
	add := func(code, msg string, sev Severity, section resume.Section) {
		issues = append(issues, Issue{Code: code, Message: msg, Severity: sev, Section: string(section)})
	}

	// Contact essentials: an ATS that cannot find an email cannot route the
	// application at all, so this is the most severe class of problem.
	if r.Header.Name == "" {
		add("missing_name", "No name found in the contact section.", SeverityHigh, resume.SectionContact)
	}
	if r.Header.Email == "" {
		add("missing_email", "No email address found. Most ATS platforms reject résumés without one.", SeverityHigh, resume.SectionContact)
	} else if !emailRe.MatchString(r.Header.Email) {
		add("invalid_email", "The email address looks malformed: "+r.Header.Email, SeverityHigh, resume.SectionContact)
	}
	if r.Header.Phone == "" {
		add("missing_phone", "No phone number found.", SeverityMedium, resume.SectionContact)
	} else if !phoneRe.MatchString(r.Header.Phone) {
		add("invalid_phone", "The phone number looks malformed: "+r.Header.Phone, SeverityLow, resume.SectionContact)
	}

	if r.Summary == "" {
		add("missing_summary", "No professional summary. This is the first thing a recruiter reads.", SeverityMedium, resume.SectionSummary)
	} else if words := len(strings.Fields(r.Summary)); words < 15 {
		add("thin_summary", "The professional summary is very short; aim for 2–3 sentences.", SeverityLow, resume.SectionSummary)
	} else if words > 120 {
		add("long_summary", "The professional summary is long; tighten it to 2–4 sentences.", SeverityLow, resume.SectionSummary)
	}

	if len(r.Experience) == 0 {
		add("missing_experience", "No work experience entries found.", SeverityHigh, resume.SectionExperience)
	}
	for _, e := range r.Experience {
		label := strings.TrimSpace(e.Role + " at " + e.Company)
		if e.Start == "" && e.End == "" {
			add("missing_dates", "No dates for "+label+". ATS parsers use dates to compute tenure.", SeverityMedium, resume.SectionExperience)
		}
		if len(e.Bullets) == 0 {
			add("no_bullets", "No bullet points for "+label+".", SeverityMedium, resume.SectionExperience)
			continue
		}
		for _, b := range e.Bullets {
			first := strings.ToLower(strings.Trim(firstWord(b), ".,:;"))
			if weakVerbs[first] {
				add("weak_verb", "Bullet opens with the weak verb \""+first+"\": "+truncate(b, 60), SeverityMedium, resume.SectionExperience)
				break // one flag per role keeps the report actionable
			}
		}
	}

	if len(r.Skills) == 0 {
		add("missing_skills", "No skills listed. This is the section ATS keyword filters read first.", SeverityHigh, resume.SectionSkills)
	} else if len(r.Skills) < 5 {
		add("thin_skills", "Only a few skills listed; most roles expect 8–15 relevant skills.", SeverityLow, resume.SectionSkills)
	}

	if len(r.Education) == 0 {
		add("missing_education", "No education entries found.", SeverityMedium, resume.SectionEducation)
	}

	// Extraction artifacts that indicate the source document was a graphic or
	// multi-column layout the ATS will also fail to read.
	if strings.Contains(text, "\t") {
		add("tab_characters", "Tab characters detected; they often indicate a table or column layout ATS parsers mis-read.", SeverityLow, "")
	}
	return issues
}

// formattingScore converts issues into a 0–100 dimension, penalizing by
// severity. High-severity problems are what actually get a résumé filtered
// out, so they cost far more.
func formattingScore(issues []Issue) int {
	penalty := 0
	for _, i := range issues {
		switch i.Severity {
		case SeverityHigh:
			penalty += 25
		case SeverityMedium:
			penalty += 10
		default:
			penalty += 3
		}
	}
	return clamp(100-penalty, 0, 100)
}

// ─── Content-quality dimension ────────────────────────────────────────

// contentQuality rewards quantified, substantive bullets — the difference
// between "Worked on APIs" and "Designed REST APIs serving 2M requests/day".
func contentQuality(r *resume.Resume) int {
	total, quantified, strong := 0, 0, 0
	for _, e := range r.Experience {
		for _, b := range e.Bullets {
			total++
			if metricRe.MatchString(b) {
				quantified++
			}
			first := strings.ToLower(strings.Trim(firstWord(b), ".,:;"))
			if first != "" && !weakVerbs[first] {
				strong++
			}
		}
	}
	if total == 0 {
		return 0
	}
	// Half the dimension for quantification, half for strong openers.
	return clamp((quantified*50/total)+(strong*50/total), 0, 100)
}

// ─── helpers ──────────────────────────────────────────────────────────

func firstWord(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
