package engines

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// ─── Résumé extraction (raw document text → canonical structure) ──────

// ExtractInput carries the text pulled out of an uploaded document.
type ExtractInput struct {
	Text string `json:"text"`
	// SourceFile and Pages are provenance recorded on the result; they do not
	// influence extraction.
	SourceFile string `json:"source_file,omitempty"`
	Pages      int    `json:"pages,omitempty"`
	OCRUsed    bool   `json:"ocr_used,omitempty"`
}

// ExtractOutput is the structured résumé recovered from the document.
type ExtractOutput struct {
	Resume resume.Resume `json:"resume"`
	// Warnings describe information the model could not confidently place.
	// Surfaced to the user so a silent omission is never mistaken for a clean
	// import.
	Warnings []string `json:"warnings,omitempty"`
}

// extractSystem instructs the model to transcribe, not to author. The
// distinction matters: this stage runs before optimization, and any invention
// here would be laundered into "extracted fact" by every later stage.
const extractSystem = `You are LumaraAI's résumé extraction engine.

You convert the raw text of an uploaded résumé into a single standardized JSON
structure. You are a TRANSCRIBER, not a writer.

ABSOLUTE RULES — violating any of these makes the output unusable:
- Copy information from the source. Never invent, infer, or embellish.
- Never invent employers, job titles, dates, schools, degrees, certifications,
  projects, technologies, metrics, or achievements.
- If a field is not present in the source, omit it. Do not guess.
- Do not rewrite, improve, or reword bullet points at this stage. Copy them
  verbatim, fixing only obvious extraction artifacts (a word split across a
  line break, a stray hyphen, duplicated whitespace).
- Preserve every distinct fact. Losing a role or a skill is as bad as inventing
  one.

SECTION NORMALIZATION — map whatever headings the source uses onto the
canonical sections. Examples:
  "Employment History", "Career History", "Professional Experience" → experience
  "Profile", "About Me", "Objective", "Summary of Qualifications" → summary
  "Technical Expertise", "Competencies", "Core Skills", "Tech Stack" → skills
  "Academic Background", "Qualifications" → education
  "Licenses", "Credentials", "Courses" → certifications
  "Honors", "Accomplishments", "Recognition" → awards

STRUCTURE RULES:
- experience must be reverse-chronological, most recent first.
- For a current role set "end" to "Present".
- Split each role's bullets into "responsibilities" (ongoing duties) and
  "achievements" (outcomes, especially quantified ones) when the source makes
  the distinction clear; otherwise put everything in "responsibilities".
- Put contact URLs in the typed fields: linkedin, github, portfolio.
- Skills: list each skill separately. If the source groups them under
  categories ("Programming Languages: Go, Python"), preserve that in
  skill_groups AND list every skill in the flat skills array.

Return ONLY valid JSON, no prose, matching exactly:
{
  "resume": {
    "header": {"name": str, "email": str, "phone": str, "location": str,
               "linkedin": str, "github": str, "portfolio": str, "links": [str]},
    "summary": str,
    "experience": [{"company": str, "role": str, "location": str,
                    "start": str, "end": str,
                    "responsibilities": [str], "achievements": [str]}],
    "education": [{"school": str, "degree": str, "field": str, "location": str,
                   "start": str, "end": str, "year": str, "gpa": str}],
    "skills": [str],
    "skill_groups": [{"category": str, "skills": [str]}],
    "projects": [{"name": str, "summary": str, "tech": [str], "link": str}],
    "certifications": [{"name": str, "issuer": str, "issued": str, "expires": str}],
    "awards": [{"name": str, "issuer": str, "date": str, "detail": str}],
    "publications": [{"title": str, "publisher": str, "date": str, "link": str}],
    "languages": [{"name": str, "proficiency": str}]
  },
  "warnings": [str]
}
Omit any field you cannot fill from the source.`

// maxExtractChars caps how much document text we send. Résumés are 2–8 KB of
// text; anything beyond this is a mis-upload (a book, a merged PDF) and would
// waste tokens and risk a truncated response.
const maxExtractChars = 60000

// ExtractResume converts raw document text into the canonical résumé
// structure. The result is normalized before return, so callers always receive
// a well-formed, reverse-chronologically ordered résumé.
func ExtractResume(ctx context.Context, p ai.Provider, model string, in ExtractInput) (*ExtractOutput, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return nil, fmt.Errorf("extract: empty document text")
	}
	if len(text) > maxExtractChars {
		text = text[:maxExtractChars]
	}

	resp, err := p.Complete(ctx, ai.CompletionRequest{
		Model: model,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: extractSystem},
			{Role: ai.RoleUser, Content: text},
		},
		MaxTokens: 8192,
		// Extraction is a transcription task: near-zero temperature minimizes
		// the model's tendency to smooth over or embellish source text.
		Temperature: 0.1,
		JSONMode:    true,
	})
	if err != nil {
		return nil, err
	}

	var out ExtractOutput
	if err := decodeJSON(resp.Content, &out); err != nil {
		return nil, fmt.Errorf("extract parse: %w", err)
	}

	out.Resume.Normalize()
	if out.Resume.IsEmpty() {
		return nil, fmt.Errorf("extract: no résumé content recovered from the document")
	}

	out.Resume.Meta = &resume.Meta{
		Source:      "upload",
		SourceFile:  in.SourceFile,
		Pages:       in.Pages,
		OCRUsed:     in.OCRUsed,
		ExtractedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return &out, nil
}

// jsonMarshalIndent renders a value as indented JSON for inclusion in a
// prompt. Indented so the model sees clear structure.
func jsonMarshalIndent(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// decodeJSON parses a model response into v, tolerating the fenced code blocks
// and leading prose that providers occasionally emit despite JSON mode.
func decodeJSON(content string, v any) error {
	s := strings.TrimSpace(content)
	if s == "" {
		return fmt.Errorf("empty response")
	}
	if err := json.Unmarshal([]byte(s), v); err == nil {
		return nil
	}
	// Strip a ```json fence if present.
	if i := strings.Index(s, "```"); i >= 0 {
		rest := s[i+3:]
		rest = strings.TrimPrefix(rest, "json")
		if j := strings.Index(rest, "```"); j >= 0 {
			if err := json.Unmarshal([]byte(strings.TrimSpace(rest[:j])), v); err == nil {
				return nil
			}
		}
	}
	// Fall back to the outermost JSON object.
	start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(s[start:end+1]), v); err == nil {
			return nil
		}
	}
	return fmt.Errorf("response was not valid JSON (got %d bytes)", len(content))
}
