package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lumara-ai/lumara/packages/shared-go/ai"
	"github.com/lumara-ai/lumara/packages/shared-go/ai/engines"
	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// Timeouts per job type. Import and tailoring each make multiple provider
// calls over large payloads; analysis makes one small one.
const (
	importTimeout   = 120 * time.Second
	tailorTimeout   = 180 * time.Second
	analysisTimeout = 60 * time.Second
)

// ─── resume_import ────────────────────────────────────────────────────

// importPayload is enqueued by the API after it has already parsed the
// uploaded document. Only text crosses the queue — never the file itself,
// which would bloat Redis and duplicate storage.
type importPayload struct {
	Text       string `json:"text"`
	SourceFile string `json:"source_file,omitempty"`
	Pages      int    `json:"pages,omitempty"`
	OCRUsed    bool   `json:"ocr_used,omitempty"`
	Title      string `json:"title,omitempty"`
	// ResumeID is the placeholder row created at upload time so the user sees
	// the résumé immediately; the worker fills it in.
	ResumeID string `json:"resume_id,omitempty"`
	// Optimize runs an optimization pass after extraction.
	Optimize   bool   `json:"optimize,omitempty"`
	TargetRole string `json:"target_role,omitempty"`
}

// ResumeImport converts an uploaded document into a standardized résumé.
//
// Extraction and optimization are separate provider calls on purpose:
// extraction must run at near-zero temperature and copy facts verbatim, while
// optimization rewrites prose. Collapsing them into one call reliably produces
// embellished "extractions".
func ResumeImport(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in importPayload
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}

		c, cancel := context.WithTimeout(ctx, importTimeout)
		defer cancel()

		extracted, err := engines.ExtractResume(c, provider, model, engines.ExtractInput{
			Text:       in.Text,
			SourceFile: in.SourceFile,
			Pages:      in.Pages,
			OCRUsed:    in.OCRUsed,
		})
		if err != nil {
			// ExtractResume already prefixes its errors; wrapping again would
			// surface "extract: extract: …" in the job record the user sees.
			return nil, err
		}

		final := extracted.Resume
		var atsScore *float64
		warnings := extracted.Warnings

		if in.Optimize {
			// A failed optimization must not lose a successful extraction — the
			// user still gets their standardized résumé.
			opt, oerr := engines.OptimizeResume(c, provider, model, engines.ResumeOptimizeInput{
				Resume:     toMap(final),
				TargetRole: in.TargetRole,
			})
			if oerr == nil && opt != nil {
				if polished, ok := resumeFromMap(opt.OptimizedResume); ok {
					// Verify the optimizer did not invent anything.
					cleaned, report := engines.StripFabrications(&extracted.Resume, polished)
					cleaned.Meta = extracted.Resume.Meta
					final = *cleaned
					if !report.Clean() {
						warnings = append(warnings,
							"Some AI-suggested additions were removed because they were not supported by your original résumé.")
					}
				}
				score := opt.ATSScore
				atsScore = &score
			} else if oerr != nil {
				warnings = append(warnings, "Optimization was skipped: "+oerr.Error())
			}
		}

		if err := persistImportedResume(ctx, hctx, in, &final, atsScore); err != nil {
			return nil, fmt.Errorf("persist: %w", err)
		}

		return &Result{
			Output: map[string]any{
				"resume":    final,
				"warnings":  warnings,
				"resume_id": in.ResumeID,
				"rendered":  final.Render(),
			},
			Provider: provider.Name(),
			Model:    model,
		}, nil
	}
}

// persistImportedResume updates the placeholder row, or inserts one if the API
// did not pre-create it.
func persistImportedResume(ctx context.Context, hctx Context, in importPayload, r *resume.Resume, atsScore *float64) error {
	title := in.Title
	if title == "" {
		title = importTitle(r, in.SourceFile)
	}

	if in.ResumeID != "" {
		rid, err := uuid.Parse(in.ResumeID)
		if err == nil {
			_, err = hctx.DB.Exec(ctx,
				`UPDATE resumes
				    SET title=$2, content=$3, ats_score=COALESCE($4, ats_score),
				        source='upload', source_filename=$5, ocr_used=$6, updated_at=now()
				  WHERE id=$1 AND user_id=$7`,
				rid, title, mustJSON(r), atsScore, in.SourceFile, in.OCRUsed, hctx.UserID)
			return err
		}
	}

	_, err := hctx.DB.Exec(ctx,
		`INSERT INTO resumes (user_id, title, content, ats_score, source, source_filename, ocr_used)
		 VALUES ($1,$2,$3,$4,'upload',$5,$6)`,
		hctx.UserID, title, mustJSON(r), atsScore, in.SourceFile, in.OCRUsed)
	return err
}

// importTitle names an imported résumé after the person and their current
// role, falling back to the filename.
func importTitle(r *resume.Resume, filename string) string {
	if len(r.Experience) > 0 && r.Experience[0].Role != "" {
		if r.Header.Name != "" {
			return r.Header.Name + " — " + r.Experience[0].Role
		}
		return r.Experience[0].Role
	}
	if r.Header.Name != "" {
		return r.Header.Name + " — Résumé"
	}
	if filename != "" {
		return filename
	}
	return "Imported résumé"
}

// ─── resume_tailor ────────────────────────────────────────────────────

type tailorPayload struct {
	Resume         resume.Resume `json:"resume"`
	JobDescription string        `json:"job_description"`
	TargetRole     string        `json:"target_role,omitempty"`
	TargetCompany  string        `json:"target_company,omitempty"`
	// ResumeID, when set, means "save the tailored result over this résumé".
	// Absent, tailoring is a preview and nothing is written.
	ResumeID string `json:"resume_id,omitempty"`
	SaveAs   string `json:"save_as,omitempty"`
}

// ResumeTailor rewrites a résumé for a specific posting.
func ResumeTailor(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, hctx Context, payload json.RawMessage) (*Result, error) {
		var in tailorPayload
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}

		c, cancel := context.WithTimeout(ctx, tailorTimeout)
		defer cancel()

		out, err := engines.TailorResume(c, provider, model, engines.TailorInput{
			Resume:         in.Resume,
			JobDescription: in.JobDescription,
			TargetRole:     in.TargetRole,
			TargetCompany:  in.TargetCompany,
		})
		if err != nil {
			return nil, err
		}

		// Persist only when asked. Tailoring is usually previewed and compared
		// against the original before the user commits to it.
		switch {
		case in.SaveAs != "":
			score := float64(out.ScoreAfter)
			_, _ = hctx.DB.Exec(ctx,
				`INSERT INTO resumes (user_id, title, content, ats_score, target_role, target_company, source)
				 VALUES ($1,$2,$3,$4,$5,$6,'tailored')`,
				hctx.UserID, in.SaveAs, mustJSON(out.Resume), score,
				nullIfEmpty(in.TargetRole), nullIfEmpty(in.TargetCompany))
		case in.ResumeID != "":
			if rid, perr := uuid.Parse(in.ResumeID); perr == nil {
				_, _ = hctx.DB.Exec(ctx,
					`UPDATE resumes SET content=$2, ats_score=$3, target_role=$4,
					                    target_company=$5, updated_at=now()
					  WHERE id=$1 AND user_id=$6`,
					rid, mustJSON(out.Resume), float64(out.ScoreAfter),
					nullIfEmpty(in.TargetRole), nullIfEmpty(in.TargetCompany), hctx.UserID)
			}
		}

		return &Result{
			Output:   withRendered(out, out.Resume),
			Provider: provider.Name(),
			Model:    model,
		}, nil
	}
}

// ─── resume_analysis ──────────────────────────────────────────────────

type analysisPayload struct {
	Resume         resume.Resume `json:"resume"`
	JobDescription string        `json:"job_description,omitempty"`
	TargetRole     string        `json:"target_role,omitempty"`
}

// ResumeAnalysis scores a résumé without modifying it.
func ResumeAnalysis(provider ai.Provider, model string) Handler {
	return func(ctx context.Context, _ Context, payload json.RawMessage) (*Result, error) {
		var in analysisPayload
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}

		c, cancel := context.WithTimeout(ctx, analysisTimeout)
		defer cancel()

		out, err := engines.AnalyzeResume(c, provider, model, engines.AnalyzeInput{
			Resume:         in.Resume,
			JobDescription: in.JobDescription,
			TargetRole:     in.TargetRole,
		})
		if err != nil {
			return nil, err
		}
		return &Result{Output: out, Provider: provider.Name(), Model: model}, nil
	}
}

// ─── helpers ──────────────────────────────────────────────────────────

// withRendered attaches the standardized plain-text rendering alongside the
// structured output so clients can display or download it without
// reimplementing the format.
func withRendered(v any, r resume.Resume) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return map[string]any{"result": v, "rendered": r.Render()}
	}
	m["rendered"] = r.Render()
	return m
}

// toMap converts a résumé to the loosely-typed shape the existing optimize
// engine takes, keeping that engine's signature untouched for compatibility.
func toMap(r resume.Resume) map[string]any {
	raw, _ := json.Marshal(r)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// resumeFromMap converts the optimizer's loose output back into the canonical
// type. Returns false when the payload is unusable, so callers can fall back
// to the pre-optimization résumé.
func resumeFromMap(m map[string]any) (*resume.Resume, bool) {
	if len(m) == 0 {
		return nil, false
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, false
	}
	var r resume.Resume
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, false
	}
	r.Normalize()
	if r.IsEmpty() {
		return nil, false
	}
	return &r, true
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
