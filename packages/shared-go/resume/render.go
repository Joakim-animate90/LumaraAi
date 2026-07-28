package resume

import (
	"fmt"
	"strings"
)

// Render produces the one supported layout: a reverse-chronological, plain
// text resume whose canonical sections are divided by horizontal rules ("---").
//
// The output is intentionally ATS-plain — no tables, columns, graphics, or
// decorative characters — because that is what applicant tracking systems
// parse reliably. Sections always appear in SectionOrder, and a section is
// emitted only when it carries content.
func (r *Resume) Render() string {
	var b strings.Builder
	first := true

	emit := func(title Section, body func(*strings.Builder)) {
		if !r.Has(title) {
			return
		}
		if !first {
			b.WriteString("\n---\n\n")
		}
		first = false
		b.WriteString(string(title))
		b.WriteString("\n\n")
		body(&b)
	}

	emit(SectionContact, r.renderContact)
	emit(SectionSummary, func(b *strings.Builder) {
		b.WriteString(r.Summary)
		b.WriteString("\n")
	})
	emit(SectionExperience, r.renderExperience)
	emit(SectionEducation, r.renderEducation)
	emit(SectionSkills, r.renderSkills)
	emit(SectionProjects, r.renderProjects)
	emit(SectionCertifications, r.renderCertifications)
	emit(SectionAwards, r.renderAwards)
	emit(SectionPublications, r.renderPublications)
	emit(SectionLanguages, r.renderLanguages)

	return strings.TrimRight(b.String(), "\n") + "\n"
}

func (r *Resume) renderContact(b *strings.Builder) {
	h := r.Header
	if h.Name != "" {
		fmt.Fprintf(b, "%s\n", h.Name)
	}
	// One contact datum per line: multi-value lines are a common cause of ATS
	// mis-parsing.
	for _, v := range []string{h.Email, h.Phone, h.Location, h.LinkedIn, h.GitHub, h.Portfolio} {
		if v != "" {
			fmt.Fprintf(b, "%s\n", v)
		}
	}
	for _, l := range h.Links {
		fmt.Fprintf(b, "%s\n", l)
	}
}

func (r *Resume) renderExperience(b *strings.Builder) {
	for i, e := range r.Experience {
		if i > 0 {
			b.WriteString("\n")
		}
		if e.Role != "" && e.Company != "" {
			fmt.Fprintf(b, "%s — %s\n", e.Role, e.Company)
		} else {
			fmt.Fprintf(b, "%s\n", firstNonEmpty(e.Role, e.Company))
		}
		if meta := joinNonEmpty(" | ", dateRange(e.Start, e.End), e.Location); meta != "" {
			fmt.Fprintf(b, "%s\n", meta)
		}
		for _, bullet := range e.Bullets {
			fmt.Fprintf(b, "- %s\n", bullet)
		}
	}
}

func (r *Resume) renderEducation(b *strings.Builder) {
	for i, e := range r.Education {
		if i > 0 {
			b.WriteString("\n")
		}
		degree := e.Degree
		if e.Field != "" {
			degree = joinNonEmpty(", ", e.Degree, e.Field)
		}
		if degree != "" && e.School != "" {
			fmt.Fprintf(b, "%s — %s\n", degree, e.School)
		} else {
			fmt.Fprintf(b, "%s\n", firstNonEmpty(degree, e.School))
		}

		when := dateRange(e.Start, e.End)
		if when == "" {
			when = e.Year
		}
		meta := joinNonEmpty(" | ", when, e.Location)
		if e.GPA != "" {
			meta = joinNonEmpty(" | ", meta, "GPA "+e.GPA)
		}
		if meta != "" {
			fmt.Fprintf(b, "%s\n", meta)
		}
		for _, d := range e.Details {
			fmt.Fprintf(b, "- %s\n", d)
		}
	}
}

func (r *Resume) renderSkills(b *strings.Builder) {
	if len(r.SkillGroups) > 0 {
		for _, g := range r.SkillGroups {
			fmt.Fprintf(b, "%s: %s\n", g.Category, strings.Join(g.Skills, ", "))
		}
		// Skills not covered by any group still need to appear.
		if extra := r.ungroupedSkills(); len(extra) > 0 {
			fmt.Fprintf(b, "Additional: %s\n", strings.Join(extra, ", "))
		}
		return
	}
	fmt.Fprintf(b, "%s\n", strings.Join(r.Skills, ", "))
}

func (r *Resume) ungroupedSkills() []string {
	grouped := map[string]bool{}
	for _, g := range r.SkillGroups {
		for _, s := range g.Skills {
			grouped[strings.ToLower(s)] = true
		}
	}
	var out []string
	for _, s := range r.Skills {
		if !grouped[strings.ToLower(s)] {
			out = append(out, s)
		}
	}
	return out
}

func (r *Resume) renderProjects(b *strings.Builder) {
	for i, p := range r.Projects {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(b, "%s\n", p.Name)
		if when := dateRange(p.Start, p.End); when != "" {
			fmt.Fprintf(b, "%s\n", when)
		}
		if p.Summary != "" {
			fmt.Fprintf(b, "%s\n", p.Summary)
		}
		if len(p.Tech) > 0 {
			fmt.Fprintf(b, "Technologies: %s\n", strings.Join(p.Tech, ", "))
		}
		if p.Link != "" {
			fmt.Fprintf(b, "%s\n", p.Link)
		}
	}
}

func (r *Resume) renderCertifications(b *strings.Builder) {
	for _, c := range r.Certifications {
		line := c.Name
		if c.Issuer != "" {
			line = joinNonEmpty(" — ", line, c.Issuer)
		}
		when := c.Issued
		if c.Expires != "" {
			when = joinNonEmpty(" – ", firstNonEmpty(c.Issued, ""), c.Expires)
		}
		if when != "" {
			line = joinNonEmpty(" | ", line, when)
		}
		fmt.Fprintf(b, "- %s\n", line)
	}
}

func (r *Resume) renderAwards(b *strings.Builder) {
	for _, a := range r.Awards {
		line := joinNonEmpty(" — ", a.Name, a.Issuer)
		line = joinNonEmpty(" | ", line, a.Date)
		if a.Detail != "" {
			line = joinNonEmpty(" — ", line, a.Detail)
		}
		fmt.Fprintf(b, "- %s\n", line)
	}
}

func (r *Resume) renderPublications(b *strings.Builder) {
	for _, p := range r.Publications {
		line := joinNonEmpty(" — ", p.Title, p.Publisher)
		line = joinNonEmpty(" | ", line, p.Date)
		line = joinNonEmpty(" | ", line, p.Link)
		fmt.Fprintf(b, "- %s\n", line)
	}
}

func (r *Resume) renderLanguages(b *strings.Builder) {
	parts := make([]string, 0, len(r.Languages))
	for _, l := range r.Languages {
		if l.Proficiency != "" {
			parts = append(parts, fmt.Sprintf("%s (%s)", l.Name, l.Proficiency))
			continue
		}
		parts = append(parts, l.Name)
	}
	fmt.Fprintf(b, "%s\n", strings.Join(parts, ", "))
}

// dateRange formats a start/end pair, rendering ongoing roles as "Present".
func dateRange(start, end string) string {
	e := end
	if IsCurrent(end) {
		e = "Present"
	}
	switch {
	case start == "" && e == "Present" && end == "":
		return "" // no dates at all — don't invent "Present"
	case start == "":
		return e
	case e == "":
		return start
	default:
		return start + " – " + e
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
