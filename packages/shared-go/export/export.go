// Package export renders a canonical résumé into downloadable documents.
//
// Both writers emit the same standardized reverse-chronological layout the
// renderer produces, so a downloaded file matches what the user saw on screen.
// Output is deliberately plain — single column, standard fonts, real text, no
// tables or graphics — because that is what applicant tracking systems parse
// reliably. A visually elaborate résumé that an ATS cannot read is worse than
// a plain one.
package export

import (
	"fmt"
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// Format identifies an output document type.
type Format string

const (
	FormatPDF  Format = "pdf"
	FormatDOCX Format = "docx"
	FormatText Format = "txt"
)

// ParseFormat resolves a user-supplied format name.
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "pdf", "":
		return FormatPDF, nil
	case "docx", "word":
		return FormatDOCX, nil
	case "txt", "text", "plain":
		return FormatText, nil
	default:
		return "", fmt.Errorf("unsupported export format %q (use pdf, docx, or txt)", s)
	}
}

// ContentType is the MIME type to serve a format as.
func (f Format) ContentType() string {
	switch f {
	case FormatPDF:
		return "application/pdf"
	case FormatDOCX:
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return "text/plain; charset=utf-8"
	}
}

func (f Format) Extension() string { return "." + string(f) }

// Render produces the document bytes for a résumé.
func Render(r *resume.Resume, f Format) ([]byte, error) {
	if r == nil || r.IsEmpty() {
		return nil, fmt.Errorf("cannot export an empty résumé")
	}
	// Work on a normalized copy so export never depends on the caller having
	// normalized first, and never mutates the caller's résumé.
	doc := *r
	doc.Normalize()

	switch f {
	case FormatPDF:
		return renderPDF(&doc)
	case FormatDOCX:
		return renderDOCX(&doc)
	case FormatText:
		return []byte(doc.Render()), nil
	default:
		return nil, fmt.Errorf("unsupported export format %q", f)
	}
}

// Filename builds a safe download filename from the résumé's owner name.
func Filename(r *resume.Resume, f Format) string {
	base := "resume"
	if r != nil && r.Header.Name != "" {
		base = slug(r.Header.Name) + "-resume"
	}
	return base + f.Extension()
}

// slug reduces a name to filename-safe ASCII. Filenames land in a
// Content-Disposition header, so anything exotic is dropped rather than
// escaped — the name is cosmetic, and correctness beats fidelity here.
func slug(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == ' ' || r == '-' || r == '_' || r == '.':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "resume"
	}
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// ─── shared document model ────────────────────────────────────────────

// block is one renderable piece of the résumé, in reading order. Both writers
// consume the same block stream, so PDF and DOCX cannot drift apart in
// content or ordering — only in typography.
type block struct {
	kind blockKind
	text string
	// secondary carries the muted right-hand detail (dates, location).
	secondary string
}

type blockKind int

const (
	blockName blockKind = iota
	blockContact
	blockSectionHeading
	blockEntryTitle // role — company, degree — school
	blockEntryMeta  // dates | location
	blockBody       // paragraph text
	blockBullet
	blockRule // horizontal divider between sections
)

// blocks flattens a résumé into the canonical ordered stream.
func blocks(r *resume.Resume) []block {
	var out []block
	first := true

	section := func(title resume.Section) {
		if !first {
			out = append(out, block{kind: blockRule})
		}
		first = false
		out = append(out, block{kind: blockSectionHeading, text: string(title)})
	}

	// Contact
	if r.Has(resume.SectionContact) {
		first = false
		if r.Header.Name != "" {
			out = append(out, block{kind: blockName, text: r.Header.Name})
		}
		if line := contactLine(r); line != "" {
			out = append(out, block{kind: blockContact, text: line})
		}
	}

	if r.Has(resume.SectionSummary) {
		section(resume.SectionSummary)
		out = append(out, block{kind: blockBody, text: r.Summary})
	}

	if r.Has(resume.SectionExperience) {
		section(resume.SectionExperience)
		for _, e := range r.Experience {
			out = append(out, block{
				kind:      blockEntryTitle,
				text:      joinDash(e.Role, e.Company),
				secondary: dateRange(e.Start, e.End),
			})
			if e.Location != "" {
				out = append(out, block{kind: blockEntryMeta, text: e.Location})
			}
			for _, b := range e.Bullets {
				out = append(out, block{kind: blockBullet, text: b})
			}
		}
	}

	if r.Has(resume.SectionEducation) {
		section(resume.SectionEducation)
		for _, e := range r.Education {
			degree := e.Degree
			if e.Field != "" {
				degree = joinComma(e.Degree, e.Field)
			}
			when := dateRange(e.Start, e.End)
			if when == "" {
				when = e.Year
			}
			out = append(out, block{
				kind:      blockEntryTitle,
				text:      joinDash(degree, e.School),
				secondary: when,
			})
			meta := e.Location
			if e.GPA != "" {
				meta = joinPipe(meta, "GPA "+e.GPA)
			}
			if meta != "" {
				out = append(out, block{kind: blockEntryMeta, text: meta})
			}
			for _, d := range e.Details {
				out = append(out, block{kind: blockBullet, text: d})
			}
		}
	}

	if r.Has(resume.SectionSkills) {
		section(resume.SectionSkills)
		if len(r.SkillGroups) > 0 {
			for _, g := range r.SkillGroups {
				out = append(out, block{kind: blockBody, text: g.Category + ": " + strings.Join(g.Skills, ", ")})
			}
		} else {
			out = append(out, block{kind: blockBody, text: strings.Join(r.Skills, ", ")})
		}
	}

	if r.Has(resume.SectionProjects) {
		section(resume.SectionProjects)
		for _, p := range r.Projects {
			out = append(out, block{kind: blockEntryTitle, text: p.Name, secondary: dateRange(p.Start, p.End)})
			if p.Summary != "" {
				out = append(out, block{kind: blockBody, text: p.Summary})
			}
			if len(p.Tech) > 0 {
				out = append(out, block{kind: blockEntryMeta, text: "Technologies: " + strings.Join(p.Tech, ", ")})
			}
			if p.Link != "" {
				out = append(out, block{kind: blockEntryMeta, text: p.Link})
			}
		}
	}

	if r.Has(resume.SectionCertifications) {
		section(resume.SectionCertifications)
		for _, c := range r.Certifications {
			line := joinDash(c.Name, c.Issuer)
			out = append(out, block{kind: blockBullet, text: line, secondary: joinPipe(c.Issued, c.Expires)})
		}
	}

	if r.Has(resume.SectionAwards) {
		section(resume.SectionAwards)
		for _, a := range r.Awards {
			line := joinDash(a.Name, a.Issuer)
			if a.Detail != "" {
				line = joinDash(line, a.Detail)
			}
			out = append(out, block{kind: blockBullet, text: line, secondary: a.Date})
		}
	}

	if r.Has(resume.SectionPublications) {
		section(resume.SectionPublications)
		for _, p := range r.Publications {
			line := joinDash(p.Title, p.Publisher)
			if p.Link != "" {
				line = joinPipe(line, p.Link)
			}
			out = append(out, block{kind: blockBullet, text: line, secondary: p.Date})
		}
	}

	if r.Has(resume.SectionLanguages) {
		section(resume.SectionLanguages)
		parts := make([]string, 0, len(r.Languages))
		for _, l := range r.Languages {
			if l.Proficiency != "" {
				parts = append(parts, fmt.Sprintf("%s (%s)", l.Name, l.Proficiency))
				continue
			}
			parts = append(parts, l.Name)
		}
		out = append(out, block{kind: blockBody, text: strings.Join(parts, ", ")})
	}

	return out
}

func contactLine(r *resume.Resume) string {
	h := r.Header
	parts := make([]string, 0, 7)
	for _, v := range []string{h.Email, h.Phone, h.Location, h.LinkedIn, h.GitHub, h.Portfolio} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	parts = append(parts, h.Links...)
	return strings.Join(parts, "  •  ")
}

// dateRange formats a start/end pair, showing ongoing roles as "Present" and
// never inventing a date when the source has none.
func dateRange(start, end string) string {
	if strings.TrimSpace(start) == "" && strings.TrimSpace(end) == "" {
		return ""
	}
	e := end
	if resume.IsCurrent(end) {
		e = "Present"
	}
	switch {
	case start == "":
		return e
	case e == "":
		return start
	default:
		return start + " – " + e
	}
}

func joinDash(a, b string) string  { return join(" — ", a, b) }
func joinComma(a, b string) string { return join(", ", a, b) }
func joinPipe(a, b string) string  { return join(" | ", a, b) }

func join(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
