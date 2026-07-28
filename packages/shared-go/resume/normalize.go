package resume

import (
	"regexp"
	"sort"
	"strings"
)

// sectionAliases maps the section headings real resumes use onto our canonical
// sections. Keys are normalized by normalizeHeading (lowercased, punctuation
// and filler stripped) before lookup, so "WORK EXPERIENCE:" and "Work
// Experience" collapse to the same key.
//
// This table is the single place to teach the system new terminology.
var sectionAliases = map[string]Section{
	// ─── Contact ──────────────────────────────────────────────────
	"contact":              SectionContact,
	"contact information":  SectionContact,
	"contact details":      SectionContact,
	"personal information": SectionContact,
	"personal details":     SectionContact,
	"details":              SectionContact,

	// ─── Professional Summary ─────────────────────────────────────
	"summary":                   SectionSummary,
	"professional summary":      SectionSummary,
	"profile":                   SectionSummary,
	"professional profile":      SectionSummary,
	"about":                     SectionSummary,
	"about me":                  SectionSummary,
	"objective":                 SectionSummary,
	"career objective":          SectionSummary,
	"career summary":            SectionSummary,
	"executive summary":         SectionSummary,
	"personal statement":        SectionSummary,
	"overview":                  SectionSummary,
	"introduction":              SectionSummary,
	"bio":                       SectionSummary,
	"biography":                 SectionSummary,
	"highlights":                SectionSummary,
	"career highlights":         SectionSummary,
	"qualifications summary":    SectionSummary,
	"summary of qualifications": SectionSummary,

	// ─── Work Experience ──────────────────────────────────────────
	"experience":              SectionExperience,
	"work experience":         SectionExperience,
	"work history":            SectionExperience,
	"employment":              SectionExperience,
	"employment history":      SectionExperience,
	"employment experience":   SectionExperience,
	"career history":          SectionExperience,
	"career experience":       SectionExperience,
	"professional experience": SectionExperience,
	"professional background": SectionExperience,
	"relevant experience":     SectionExperience,
	"industry experience":     SectionExperience,
	"work":                    SectionExperience,
	"positions":               SectionExperience,
	"positions held":          SectionExperience,
	"roles":                   SectionExperience,
	"appointments":            SectionExperience,

	// ─── Education ────────────────────────────────────────────────
	"education":               SectionEducation,
	"education history":       SectionEducation,
	"educational background":  SectionEducation,
	"academic background":     SectionEducation,
	"academics":               SectionEducation,
	"academic history":        SectionEducation,
	"academic qualifications": SectionEducation,
	"qualifications":          SectionEducation,
	"training":                SectionEducation,
	"training and education":  SectionEducation,
	"degrees":                 SectionEducation,
	"schooling":               SectionEducation,

	// ─── Skills ───────────────────────────────────────────────────
	"skills":                  SectionSkills,
	"technical skills":        SectionSkills,
	"core skills":             SectionSkills,
	"key skills":              SectionSkills,
	"technical expertise":     SectionSkills,
	"expertise":               SectionSkills,
	"competencies":            SectionSkills,
	"core competencies":       SectionSkills,
	"areas of expertise":      SectionSkills,
	"technologies":            SectionSkills,
	"tech stack":              SectionSkills,
	"technical proficiencies": SectionSkills,
	"proficiencies":           SectionSkills,
	"tools":                   SectionSkills,
	"tools and technologies":  SectionSkills,
	"strengths":               SectionSkills,
	"capabilities":            SectionSkills,
	"specialties":             SectionSkills,
	"specializations":         SectionSkills,

	// ─── Projects ─────────────────────────────────────────────────
	"projects":                  SectionProjects,
	"personal projects":         SectionProjects,
	"side projects":             SectionProjects,
	"selected projects":         SectionProjects,
	"key projects":              SectionProjects,
	"notable projects":          SectionProjects,
	"portfolio":                 SectionProjects,
	"open source":               SectionProjects,
	"open source contributions": SectionProjects,

	// ─── Certifications ───────────────────────────────────────────
	"certifications":              SectionCertifications,
	"certification":               SectionCertifications,
	"certificates":                SectionCertifications,
	"licenses":                    SectionCertifications,
	"licenses and certifications": SectionCertifications,
	"licences":                    SectionCertifications,
	"credentials":                 SectionCertifications,
	"professional certifications": SectionCertifications,
	"courses":                     SectionCertifications,
	"courses and certifications":  SectionCertifications,

	// ─── Awards ───────────────────────────────────────────────────
	"awards":            SectionAwards,
	"honors":            SectionAwards,
	"honours":           SectionAwards,
	"awards and honors": SectionAwards,
	"honors and awards": SectionAwards,
	"achievements":      SectionAwards,
	"accomplishments":   SectionAwards,
	"recognition":       SectionAwards,
	"scholarships":      SectionAwards,

	// ─── Publications ─────────────────────────────────────────────
	"publications":           SectionPublications,
	"papers":                 SectionPublications,
	"research":               SectionPublications,
	"research publications":  SectionPublications,
	"patents":                SectionPublications,
	"talks":                  SectionPublications,
	"presentations":          SectionPublications,
	"talks and publications": SectionPublications,

	// ─── Languages ────────────────────────────────────────────────
	"languages":            SectionLanguages,
	"language skills":      SectionLanguages,
	"spoken languages":     SectionLanguages,
	"language proficiency": SectionLanguages,
}

var (
	headingCleanRe = regexp.MustCompile(`[^a-z0-9&\s]+`)
	spaceRe        = regexp.MustCompile(`\s+`)
)

// normalizeHeading reduces a raw heading to a lookup key: lowercase, no
// punctuation or decoration, collapsed whitespace, no leading/trailing filler.
func normalizeHeading(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = headingCleanRe.ReplaceAllString(s, " ")
	s = spaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	// "&" is meaningful in "tools & technologies" but we index with "and".
	s = strings.ReplaceAll(s, " & ", " and ")
	return s
}

// NormalizeSectionName maps a raw resume heading onto its canonical section.
// The second return value reports whether the heading was recognized; callers
// decide whether an unknown heading is dropped or preserved.
func NormalizeSectionName(raw string) (Section, bool) {
	key := normalizeHeading(raw)
	if key == "" {
		return "", false
	}
	if s, ok := sectionAliases[key]; ok {
		return s, true
	}
	// Fall back to a containment check so decorated headings like
	// "Professional Experience (2015–2024)" still resolve. Longest alias wins
	// to avoid "experience" shadowing "professional experience".
	var best Section
	bestLen := 0
	for alias, sec := range sectionAliases {
		if len(alias) > bestLen && strings.Contains(key, alias) {
			best, bestLen = sec, len(alias)
		}
	}
	if bestLen > 0 {
		return best, true
	}
	return "", false
}

// ─── Structural normalization ─────────────────────────────────────────

// Normalize puts a resume into canonical form. It is idempotent, never
// invents content, and never drops facts:
//
//   - trims whitespace everywhere
//   - merges Responsibilities + Achievements into Bullets (dedup, order-stable)
//   - removes exact-duplicate bullets, skills, and entries
//   - classifies loose header links into linkedin/github/portfolio
//   - sorts Experience and Education reverse-chronologically (current first)
//   - drops entries that are entirely empty
//
// Call this after any parse, AI round-trip, or user edit.
func (r *Resume) Normalize() {
	r.Header.normalize()
	r.Summary = collapseSpace(r.Summary)

	r.Experience = normalizeExperience(r.Experience)
	r.Education = normalizeEducation(r.Education)
	r.Skills = dedupeStrings(trimAll(r.Skills))
	r.SkillGroups = normalizeSkillGroups(r.SkillGroups)

	// Every grouped skill must also appear in the flat list so consumers that
	// ignore groups still see the full set.
	if len(r.SkillGroups) > 0 {
		flat := append([]string{}, r.Skills...)
		for _, g := range r.SkillGroups {
			flat = append(flat, g.Skills...)
		}
		r.Skills = dedupeStrings(flat)
	}

	r.Projects = normalizeProjects(r.Projects)
	r.Certifications = normalizeCertifications(r.Certifications)
	r.Awards = normalizeAwards(r.Awards)
	r.Publications = normalizePublications(r.Publications)
	r.Languages = normalizeLanguages(r.Languages)

	sortExperienceReverseChron(r.Experience)
	sortEducationReverseChron(r.Education)
}

var (
	linkedInRe = regexp.MustCompile(`(?i)linkedin\.com/`)
	gitHubRe   = regexp.MustCompile(`(?i)github\.com/`)
)

func (h *Header) normalize() {
	h.Name = collapseSpace(h.Name)
	h.Email = strings.TrimSpace(h.Email)
	h.Phone = collapseSpace(h.Phone)
	h.Location = collapseSpace(h.Location)
	h.LinkedIn = strings.TrimSpace(h.LinkedIn)
	h.GitHub = strings.TrimSpace(h.GitHub)
	h.Portfolio = strings.TrimSpace(h.Portfolio)

	// Promote recognizable URLs out of the untyped Links bag.
	var rest []string
	for _, l := range trimAll(h.Links) {
		switch {
		case linkedInRe.MatchString(l):
			if h.LinkedIn == "" {
				h.LinkedIn = l
				continue
			}
		case gitHubRe.MatchString(l):
			if h.GitHub == "" {
				h.GitHub = l
				continue
			}
		}
		rest = append(rest, l)
	}
	// A single remaining URL is almost always the personal site.
	if h.Portfolio == "" && len(rest) == 1 && strings.Contains(rest[0], ".") {
		h.Portfolio = rest[0]
		rest = nil
	}
	h.Links = dedupeStrings(rest)
}

func normalizeExperience(in []Experience) []Experience {
	out := make([]Experience, 0, len(in))
	for _, e := range in {
		e.Company = collapseSpace(e.Company)
		e.Role = collapseSpace(e.Role)
		e.Location = collapseSpace(e.Location)
		e.Start = collapseSpace(e.Start)
		e.End = collapseSpace(e.End)
		e.Responsibilities = dedupeStrings(trimAll(e.Responsibilities))
		e.Achievements = dedupeStrings(trimAll(e.Achievements))

		// Bullets is the union and stays the render-ready field. Preserve the
		// caller's explicit bullets first, then fold in the semantic split.
		merged := append([]string{}, trimAll(e.Bullets)...)
		merged = append(merged, e.Responsibilities...)
		merged = append(merged, e.Achievements...)
		e.Bullets = dedupeStrings(merged)

		if e.Company == "" && e.Role == "" && len(e.Bullets) == 0 {
			continue // nothing usable
		}
		out = append(out, e)
	}
	return out
}

func normalizeEducation(in []Education) []Education {
	out := make([]Education, 0, len(in))
	for _, e := range in {
		e.School = collapseSpace(e.School)
		e.Degree = collapseSpace(e.Degree)
		e.Field = collapseSpace(e.Field)
		e.Location = collapseSpace(e.Location)
		e.Year = collapseSpace(e.Year)
		e.Start = collapseSpace(e.Start)
		e.End = collapseSpace(e.End)
		e.GPA = collapseSpace(e.GPA)
		e.Details = dedupeStrings(trimAll(e.Details))

		// Keep Year and End consistent so either field alone is meaningful.
		if e.Year == "" && e.End != "" {
			e.Year = e.End
		}
		if e.End == "" && e.Year != "" {
			e.End = e.Year
		}
		if e.School == "" && e.Degree == "" {
			continue
		}
		out = append(out, e)
	}
	return out
}

func normalizeSkillGroups(in []SkillGroup) []SkillGroup {
	out := make([]SkillGroup, 0, len(in))
	for _, g := range in {
		g.Category = collapseSpace(g.Category)
		g.Skills = dedupeStrings(trimAll(g.Skills))
		if g.Category == "" || len(g.Skills) == 0 {
			continue
		}
		out = append(out, g)
	}
	return out
}

func normalizeProjects(in []Project) []Project {
	out := make([]Project, 0, len(in))
	for _, p := range in {
		p.Name = collapseSpace(p.Name)
		p.Summary = collapseSpace(p.Summary)
		p.Link = strings.TrimSpace(p.Link)
		p.Start = collapseSpace(p.Start)
		p.End = collapseSpace(p.End)
		p.Tech = dedupeStrings(trimAll(p.Tech))
		if p.Name == "" && p.Summary == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func normalizeCertifications(in []Certification) []Certification {
	out := make([]Certification, 0, len(in))
	for _, c := range in {
		c.Name = collapseSpace(c.Name)
		c.Issuer = collapseSpace(c.Issuer)
		c.Issued = collapseSpace(c.Issued)
		c.Expires = collapseSpace(c.Expires)
		c.Credential = collapseSpace(c.Credential)
		if c.Name == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func normalizeAwards(in []Award) []Award {
	out := make([]Award, 0, len(in))
	for _, a := range in {
		a.Name = collapseSpace(a.Name)
		a.Issuer = collapseSpace(a.Issuer)
		a.Date = collapseSpace(a.Date)
		a.Detail = collapseSpace(a.Detail)
		if a.Name == "" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func normalizePublications(in []Publication) []Publication {
	out := make([]Publication, 0, len(in))
	for _, p := range in {
		p.Title = collapseSpace(p.Title)
		p.Publisher = collapseSpace(p.Publisher)
		p.Date = collapseSpace(p.Date)
		p.Link = strings.TrimSpace(p.Link)
		if p.Title == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func normalizeLanguages(in []Language) []Language {
	out := make([]Language, 0, len(in))
	seen := map[string]bool{}
	for _, l := range in {
		l.Name = collapseSpace(l.Name)
		l.Proficiency = collapseSpace(l.Proficiency)
		if l.Name == "" || seen[strings.ToLower(l.Name)] {
			continue
		}
		seen[strings.ToLower(l.Name)] = true
		out = append(out, l)
	}
	return out
}

// sortExperienceReverseChron orders roles newest-first. Current roles (open
// end date) float to the top. Entries whose dates we cannot parse keep their
// relative order below the parseable ones, so a bad date never reshuffles a
// resume arbitrarily.
func sortExperienceReverseChron(xs []Experience) {
	sort.SliceStable(xs, func(i, j int) bool {
		return laterThan(xs[i].Start, xs[i].End, xs[j].Start, xs[j].End)
	})
}

func sortEducationReverseChron(xs []Education) {
	sort.SliceStable(xs, func(i, j int) bool {
		ei, ej := firstNonEmpty(xs[i].End, xs[i].Year), firstNonEmpty(xs[j].End, xs[j].Year)
		return laterThan(xs[i].Start, ei, xs[j].Start, ej)
	})
}

// laterThan reports whether entry A should sort before entry B in a
// reverse-chronological list.
func laterThan(startA, endA, startB, endB string) bool {
	a, aOK := entryRank(startA, endA)
	b, bOK := entryRank(startB, endB)
	switch {
	case aOK && bOK:
		return a > b
	case aOK:
		return true // parseable dates outrank unparseable ones
	default:
		return false
	}
}

// entryRank scores an entry for ordering: ongoing roles rank above everything,
// otherwise the end date decides, falling back to the start date.
func entryRank(start, end string) (int, bool) {
	// No date information at all. An empty end date only means "ongoing" when
	// there is a start date to be ongoing from — otherwise the entry is simply
	// undated and must not outrank real dates.
	if strings.TrimSpace(start) == "" && strings.TrimSpace(end) == "" {
		return 0, false
	}
	if IsCurrent(end) {
		// Ongoing: rank by start so two current roles order sensibly, but keep
		// them above every finished role.
		if d, ok := ParseDate(start); ok {
			return currentRankBase + d.rank(), true
		}
		return currentRankBase, true
	}
	if d, ok := ParseDate(end); ok {
		return d.rank(), true
	}
	if d, ok := ParseDate(start); ok {
		return d.rank(), true
	}
	return 0, false
}

// currentRankBase sits above any real date rank (year 9999 * 12).
const currentRankBase = 120000

// ─── small helpers ────────────────────────────────────────────────────

func collapseSpace(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

func trimAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := collapseSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// dedupeStrings removes case-insensitive duplicates, keeping first occurrence
// and its original casing.
func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		k := strings.ToLower(s)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
