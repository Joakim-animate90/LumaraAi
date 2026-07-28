package resume

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeSectionName(t *testing.T) {
	cases := []struct {
		in   string
		want Section
	}{
		// The variants called out in the spec.
		{"Employment History", SectionExperience},
		{"Experience", SectionExperience},
		{"Career History", SectionExperience},
		{"Profile", SectionSummary},
		{"About Me", SectionSummary},
		{"Technical Expertise", SectionSkills},
		{"Competencies", SectionSkills},

		// Casing, punctuation, and decoration must not matter.
		{"WORK EXPERIENCE", SectionExperience},
		{"work experience:", SectionExperience},
		{"  Professional   Summary  ", SectionSummary},
		{"EDUCATION & TRAINING", SectionEducation},
		{"Tools & Technologies", SectionSkills},

		// Containment fallback for decorated headings.
		{"Professional Experience (2015–2024)", SectionExperience},
		{"Key Skills and Abilities", SectionSkills},

		// Optional sections.
		{"Licenses and Certifications", SectionCertifications},
		{"Honors and Awards", SectionAwards},
		{"Spoken Languages", SectionLanguages},
		{"Selected Projects", SectionProjects},
		{"Patents", SectionPublications},
	}
	for _, c := range cases {
		got, ok := NormalizeSectionName(c.in)
		if !ok {
			t.Errorf("NormalizeSectionName(%q): not recognized", c.in)
			continue
		}
		if got != c.want {
			t.Errorf("NormalizeSectionName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNormalizeSectionName_LongestAliasWins(t *testing.T) {
	// "professional experience" contains "experience"; both map to Experience,
	// but the guard matters for headings where a short alias would mislead.
	got, ok := NormalizeSectionName("Summary of Qualifications")
	if !ok || got != SectionSummary {
		t.Fatalf("got %q ok=%v, want Professional Summary", got, ok)
	}
}

func TestNormalizeSectionName_Unknown(t *testing.T) {
	for _, in := range []string{"", "   ", "References Available On Request", "Hobbies"} {
		if s, ok := NormalizeSectionName(in); ok {
			t.Errorf("NormalizeSectionName(%q) unexpectedly matched %q", in, s)
		}
	}
}

func TestNormalize_MergesBulletsWithoutLosingFacts(t *testing.T) {
	r := &Resume{
		Experience: []Experience{{
			Company:          "Acme",
			Role:             "Engineer",
			Responsibilities: []string{"Built APIs", "  Built APIs  "}, // dup w/ whitespace
			Achievements:     []string{"Cut latency 40%"},
		}},
	}
	r.Normalize()

	e := r.Experience[0]
	if len(e.Bullets) != 2 {
		t.Fatalf("bullets = %v, want the union of responsibilities+achievements", e.Bullets)
	}
	if e.Bullets[0] != "Built APIs" || e.Bullets[1] != "Cut latency 40%" {
		t.Errorf("bullets not merged in order: %v", e.Bullets)
	}
	// The semantic split must survive alongside the merged view.
	if len(e.Responsibilities) != 1 || len(e.Achievements) != 1 {
		t.Errorf("semantic split lost: resp=%v ach=%v", e.Responsibilities, e.Achievements)
	}
}

func TestNormalize_IsIdempotent(t *testing.T) {
	r := &Resume{
		Header: Header{Name: "Ada  Lovelace", Links: []string{"https://github.com/ada"}},
		Experience: []Experience{
			{Company: "B", Role: "Dev", Start: "2019", End: "2021", Bullets: []string{"x"}},
			{Company: "A", Role: "Dev", Start: "2021", End: "Present", Bullets: []string{"y"}},
		},
		Skills: []string{"Go", "go", " Go "},
	}
	r.Normalize()
	first, _ := json.Marshal(r)
	r.Normalize()
	second, _ := json.Marshal(r)
	if string(first) != string(second) {
		t.Fatalf("Normalize not idempotent:\n1: %s\n2: %s", first, second)
	}
}

func TestNormalize_DedupesSkillsCaseInsensitively(t *testing.T) {
	r := &Resume{Skills: []string{"Go", "go", "GO", "Python"}}
	r.Normalize()
	if len(r.Skills) != 2 || r.Skills[0] != "Go" || r.Skills[1] != "Python" {
		t.Fatalf("skills = %v, want [Go Python] preserving first casing", r.Skills)
	}
}

func TestNormalize_ClassifiesHeaderLinks(t *testing.T) {
	r := &Resume{Header: Header{Links: []string{
		"https://www.linkedin.com/in/ada",
		"https://github.com/ada",
	}}}
	r.Normalize()
	if r.Header.LinkedIn == "" {
		t.Error("linkedin URL not promoted out of Links")
	}
	if r.Header.GitHub == "" {
		t.Error("github URL not promoted out of Links")
	}
	if len(r.Header.Links) != 0 {
		t.Errorf("Links should be empty after promotion, got %v", r.Header.Links)
	}
}

func TestNormalize_SingleUnknownLinkBecomesPortfolio(t *testing.T) {
	r := &Resume{Header: Header{Links: []string{"https://ada.dev"}}}
	r.Normalize()
	if r.Header.Portfolio != "https://ada.dev" {
		t.Fatalf("portfolio = %q, want the lone link", r.Header.Portfolio)
	}
}

func TestNormalize_SkillGroupsFoldIntoFlatSkills(t *testing.T) {
	r := &Resume{
		Skills:      []string{"Go"},
		SkillGroups: []SkillGroup{{Category: "Cloud", Skills: []string{"AWS", "Go"}}},
	}
	r.Normalize()
	if len(r.Skills) != 2 {
		t.Fatalf("skills = %v, want flat union [Go AWS]", r.Skills)
	}
}

func TestNormalize_DropsEmptyEntries(t *testing.T) {
	r := &Resume{
		Experience:     []Experience{{}, {Company: "Acme"}},
		Education:      []Education{{}, {School: "MIT"}},
		Certifications: []Certification{{Issuer: "AWS"}}, // no name -> dropped
	}
	r.Normalize()
	if len(r.Experience) != 1 || len(r.Education) != 1 {
		t.Fatalf("empty entries not dropped: exp=%d edu=%d", len(r.Experience), len(r.Education))
	}
	if len(r.Certifications) != 0 {
		t.Errorf("certification without a name should be dropped, got %v", r.Certifications)
	}
}

func TestNormalize_ReverseChronologicalOrdering(t *testing.T) {
	r := &Resume{Experience: []Experience{
		{Company: "Oldest", Start: "Jan 2015", End: "Dec 2017"},
		{Company: "Current", Start: "Mar 2022", End: "Present"},
		{Company: "Middle", Start: "2018", End: "2022"},
	}}
	r.Normalize()

	want := []string{"Current", "Middle", "Oldest"}
	for i, w := range want {
		if r.Experience[i].Company != w {
			t.Fatalf("position %d = %q, want %q (order: %v)", i, r.Experience[i].Company, w, companies(r))
		}
	}
}

func TestNormalize_UnparseableDatesKeepRelativeOrder(t *testing.T) {
	r := &Resume{Experience: []Experience{
		{Company: "NoDates1"},
		{Company: "Dated", Start: "2020", End: "2021"},
		{Company: "NoDates2"},
	}}
	r.Normalize()
	// Dated entry floats above undated ones; undated keep their input order.
	if r.Experience[0].Company != "Dated" {
		t.Fatalf("dated entry should sort first, got %v", companies(r))
	}
	if r.Experience[1].Company != "NoDates1" || r.Experience[2].Company != "NoDates2" {
		t.Fatalf("undated entries lost stable order: %v", companies(r))
	}
}

func TestNormalize_EducationYearEndStayConsistent(t *testing.T) {
	r := &Resume{Education: []Education{{School: "MIT", Year: "2015"}}}
	r.Normalize()
	if r.Education[0].End != "2015" {
		t.Errorf("End should mirror Year, got %q", r.Education[0].End)
	}
}

func TestBackwardCompatibility_LegacyJSONRoundTrips(t *testing.T) {
	// A resume written by the pre-intelligence schema must deserialize into the
	// canonical type without losing any field.
	legacy := `{
	  "header": {"name":"Ada","email":"ada@example.com","phone":"+1 555","location":"London","links":["https://ada.dev"]},
	  "summary": "Engineer.",
	  "experience": [{"company":"Acme","role":"Dev","start":"2020","end":"2022","bullets":["Shipped X"]}],
	  "education": [{"school":"MIT","degree":"BSc","year":"2015"}],
	  "skills": ["Go"],
	  "projects": [{"name":"P","summary":"S","tech":["Go"]}]
	}`
	var r Resume
	if err := json.Unmarshal([]byte(legacy), &r); err != nil {
		t.Fatalf("legacy resume failed to decode: %v", err)
	}
	if r.Header.Name != "Ada" || r.Summary != "Engineer." ||
		len(r.Experience) != 1 || r.Experience[0].Bullets[0] != "Shipped X" ||
		len(r.Education) != 1 || r.Education[0].Year != "2015" ||
		len(r.Skills) != 1 || len(r.Projects) != 1 {
		t.Fatalf("legacy fields lost in decode: %+v", r)
	}

	// And re-encoding must keep the field names the existing web editor reads.
	out, _ := json.Marshal(&r)
	for _, key := range []string{`"header"`, `"summary"`, `"experience"`, `"education"`, `"skills"`, `"projects"`, `"bullets"`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("re-encoded resume missing legacy key %s", key)
		}
	}
}

func TestSectionHelpers(t *testing.T) {
	empty := &Resume{}
	if !empty.IsEmpty() {
		t.Error("blank resume should be empty")
	}
	if got := empty.MissingRequiredSections(); len(got) != len(RequiredSections) {
		t.Errorf("missing = %v, want all required sections", got)
	}

	full := &Resume{
		Header:     Header{Name: "Ada"},
		Summary:    "s",
		Experience: []Experience{{Company: "Acme"}},
		Education:  []Education{{School: "MIT"}},
		Skills:     []string{"Go"},
	}
	if full.IsEmpty() {
		t.Error("populated resume reported empty")
	}
	if got := full.MissingRequiredSections(); len(got) != 0 {
		t.Errorf("missing = %v, want none", got)
	}
}

func companies(r *Resume) []string {
	out := make([]string, len(r.Experience))
	for i, e := range r.Experience {
		out[i] = e.Company
	}
	return out
}
