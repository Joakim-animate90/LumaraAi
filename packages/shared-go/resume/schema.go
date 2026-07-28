// Package resume defines LumaraAI's single canonical resume format and the
// normalization rules that map arbitrary uploaded resumes onto it.
//
// There is exactly one supported layout: reverse-chronological. Every workflow
// (manual creation, PDF import, JD tailoring) converges on the Resume type
// below, so downstream consumers — renderer, ATS analyzer, web editor — only
// ever deal with one shape.
//
// Backward compatibility: the JSON tags of the original fields (header,
// summary, experience, education, skills, projects) are unchanged from the
// pre-intelligence schema. Everything added here is optional and omitempty, so
// resumes written by the old code deserialize cleanly and resumes written by
// the new code still render in the existing web editor.
package resume

// Resume is the canonical, standardized resume. Section order in the rendered
// document is fixed by SectionOrder, not by field order here.
type Resume struct {
	Header  Header `json:"header"`
	Summary string `json:"summary,omitempty"`

	Experience []Experience `json:"experience,omitempty"`
	Education  []Education  `json:"education,omitempty"`
	Skills     []string     `json:"skills,omitempty"`

	// SkillGroups is an optional categorized view of Skills ("Languages",
	// "Cloud & Infrastructure"). Skills always holds the flat union so
	// consumers that don't understand groups still see every skill.
	SkillGroups []SkillGroup `json:"skill_groups,omitempty"`

	// Optional sections, rendered after Skills only when non-empty.
	Projects       []Project       `json:"projects,omitempty"`
	Certifications []Certification `json:"certifications,omitempty"`
	Awards         []Award         `json:"awards,omitempty"`
	Publications   []Publication   `json:"publications,omitempty"`
	Languages      []Language      `json:"languages,omitempty"`

	// Meta carries provenance for imported resumes. Never rendered.
	Meta *Meta `json:"meta,omitempty"`
}

type Header struct {
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Location string `json:"location,omitempty"`

	LinkedIn  string `json:"linkedin,omitempty"`
	GitHub    string `json:"github,omitempty"`
	Portfolio string `json:"portfolio,omitempty"`

	// Links holds any URL we could not classify into the typed fields above.
	// Present in the original schema, so it stays.
	Links []string `json:"links,omitempty"`
}

type Experience struct {
	Company  string `json:"company,omitempty"`
	Role     string `json:"role,omitempty"`
	Location string `json:"location,omitempty"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`

	// Bullets is the canonical, render-ready list and the field the existing
	// web editor reads. It is always the deduplicated union of Responsibilities
	// and Achievements, so it is never empty when either of those is set.
	Bullets []string `json:"bullets,omitempty"`

	// Responsibilities and Achievements preserve the semantic split when a
	// source resume distinguishes them. Optional and purely additive.
	Responsibilities []string `json:"responsibilities,omitempty"`
	Achievements     []string `json:"achievements,omitempty"`
}

type Education struct {
	School   string `json:"school,omitempty"`
	Degree   string `json:"degree,omitempty"`
	Field    string `json:"field,omitempty"`
	Location string `json:"location,omitempty"`
	// Year is the original single-value field; Start/End are the richer form.
	Year    string   `json:"year,omitempty"`
	Start   string   `json:"start,omitempty"`
	End     string   `json:"end,omitempty"`
	GPA     string   `json:"gpa,omitempty"`
	Details []string `json:"details,omitempty"`
}

type SkillGroup struct {
	Category string   `json:"category"`
	Skills   []string `json:"skills"`
}

type Project struct {
	Name    string   `json:"name,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Tech    []string `json:"tech,omitempty"`
	Link    string   `json:"link,omitempty"`
	Start   string   `json:"start,omitempty"`
	End     string   `json:"end,omitempty"`
}

type Certification struct {
	Name       string `json:"name,omitempty"`
	Issuer     string `json:"issuer,omitempty"`
	Issued     string `json:"issued,omitempty"`
	Expires    string `json:"expires,omitempty"`
	Credential string `json:"credential,omitempty"`
}

type Award struct {
	Name   string `json:"name,omitempty"`
	Issuer string `json:"issuer,omitempty"`
	Date   string `json:"date,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Publication struct {
	Title     string `json:"title,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Date      string `json:"date,omitempty"`
	Link      string `json:"link,omitempty"`
}

type Language struct {
	Name        string `json:"name,omitempty"`
	Proficiency string `json:"proficiency,omitempty"`
}

// Meta records how an imported resume reached us. Useful for debugging bad
// extractions and for telling the user their scan needed OCR.
type Meta struct {
	Source      string `json:"source,omitempty"`      // "upload" | "manual" | "generated"
	SourceFile  string `json:"source_file,omitempty"` // original filename
	Pages       int    `json:"pages,omitempty"`
	OCRUsed     bool   `json:"ocr_used,omitempty"`
	ExtractedAt string `json:"extracted_at,omitempty"` // RFC3339
}

// Section identifies a canonical resume section.
type Section string

const (
	SectionContact        Section = "Contact Information"
	SectionSummary        Section = "Professional Summary"
	SectionExperience     Section = "Work Experience"
	SectionEducation      Section = "Education"
	SectionSkills         Section = "Skills"
	SectionProjects       Section = "Projects"
	SectionCertifications Section = "Certifications"
	SectionAwards         Section = "Awards"
	SectionPublications   Section = "Publications"
	SectionLanguages      Section = "Languages"
)

// RequiredSections are the five sections every standardized resume renders,
// in this exact order. This ordering is the format contract.
var RequiredSections = []Section{
	SectionContact,
	SectionSummary,
	SectionExperience,
	SectionEducation,
	SectionSkills,
}

// OptionalSections may follow Skills, in this order, when non-empty.
var OptionalSections = []Section{
	SectionProjects,
	SectionCertifications,
	SectionAwards,
	SectionPublications,
	SectionLanguages,
}

// SectionOrder is the full canonical ordering.
var SectionOrder = append(append([]Section{}, RequiredSections...), OptionalSections...)

// Has reports whether the section carries any content.
func (r *Resume) Has(s Section) bool {
	switch s {
	case SectionContact:
		h := r.Header
		return h.Name != "" || h.Email != "" || h.Phone != "" || h.Location != "" ||
			h.LinkedIn != "" || h.GitHub != "" || h.Portfolio != "" || len(h.Links) > 0
	case SectionSummary:
		return r.Summary != ""
	case SectionExperience:
		return len(r.Experience) > 0
	case SectionEducation:
		return len(r.Education) > 0
	case SectionSkills:
		return len(r.Skills) > 0 || len(r.SkillGroups) > 0
	case SectionProjects:
		return len(r.Projects) > 0
	case SectionCertifications:
		return len(r.Certifications) > 0
	case SectionAwards:
		return len(r.Awards) > 0
	case SectionPublications:
		return len(r.Publications) > 0
	case SectionLanguages:
		return len(r.Languages) > 0
	}
	return false
}

// PresentSections lists the canonical sections that currently hold content.
func (r *Resume) PresentSections() []Section {
	var out []Section
	for _, s := range SectionOrder {
		if r.Has(s) {
			out = append(out, s)
		}
	}
	return out
}

// MissingRequiredSections lists required sections with no content. Used by the
// ATS analyzer for completeness scoring and by validation for user messaging.
func (r *Resume) MissingRequiredSections() []Section {
	var out []Section
	for _, s := range RequiredSections {
		if !r.Has(s) {
			out = append(out, s)
		}
	}
	return out
}

// IsEmpty reports whether the resume carries no usable content at all. An
// import that yields an empty resume is surfaced to the user as an error
// rather than silently persisted.
func (r *Resume) IsEmpty() bool {
	return len(r.PresentSections()) == 0
}
