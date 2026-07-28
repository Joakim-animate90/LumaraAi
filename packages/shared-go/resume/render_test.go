package resume

import (
	"strings"
	"testing"
)

func fullResume() *Resume {
	r := &Resume{
		Header: Header{
			Name: "Ada Lovelace", Email: "ada@example.com", Phone: "+1 555 0100",
			Location: "London, UK", LinkedIn: "linkedin.com/in/ada", GitHub: "github.com/ada",
		},
		Summary: "Backend engineer focused on distributed systems.",
		Experience: []Experience{
			{Company: "Acme", Role: "Senior Engineer", Start: "Mar 2022", End: "Present",
				Location: "Remote", Bullets: []string{"Designed REST APIs", "Cut p99 latency 40%"}},
			{Company: "Globex", Role: "Engineer", Start: "2018", End: "2022",
				Bullets: []string{"Built ETL pipeline"}},
		},
		Education: []Education{{School: "MIT", Degree: "BSc", Field: "CS", Year: "2015", GPA: "3.9"}},
		Skills:    []string{"Go", "PostgreSQL", "Kubernetes"},
	}
	r.Normalize()
	return r
}

func TestRender_SectionOrderAndSeparators(t *testing.T) {
	out := fullResume().Render()

	// Required sections appear, in canonical order.
	order := []string{
		string(SectionContact), string(SectionSummary),
		string(SectionExperience), string(SectionEducation), string(SectionSkills),
	}
	prev := -1
	for _, s := range order {
		idx := strings.Index(out, s)
		if idx < 0 {
			t.Fatalf("rendered resume missing section %q:\n%s", s, out)
		}
		if idx <= prev {
			t.Fatalf("section %q out of canonical order:\n%s", s, out)
		}
		prev = idx
	}

	// Sections are divided by horizontal rules: 5 sections -> 4 dividers.
	if got := strings.Count(out, "\n---\n"); got != 4 {
		t.Errorf("divider count = %d, want 4:\n%s", got, out)
	}
}

func TestRender_OmitsEmptySections(t *testing.T) {
	r := &Resume{Header: Header{Name: "Ada"}, Skills: []string{"Go"}}
	r.Normalize()
	out := r.Render()

	if strings.Contains(out, string(SectionExperience)) {
		t.Errorf("empty Work Experience section rendered:\n%s", out)
	}
	// Two sections -> exactly one divider.
	if got := strings.Count(out, "\n---\n"); got != 1 {
		t.Errorf("divider count = %d, want 1:\n%s", got, out)
	}
}

func TestRender_OptionalSectionsFollowSkills(t *testing.T) {
	r := fullResume()
	r.Projects = []Project{{Name: "Analytics", Summary: "Realtime dashboards", Tech: []string{"Go"}}}
	r.Certifications = []Certification{{Name: "CKA", Issuer: "CNCF", Issued: "2023"}}
	r.Languages = []Language{{Name: "English", Proficiency: "Native"}}
	r.Normalize()
	out := r.Render()

	skills := strings.Index(out, string(SectionSkills))
	for _, s := range []Section{SectionProjects, SectionCertifications, SectionLanguages} {
		idx := strings.Index(out, string(s))
		if idx < 0 {
			t.Fatalf("missing optional section %q:\n%s", s, out)
		}
		if idx < skills {
			t.Errorf("optional section %q rendered before Skills:\n%s", s, out)
		}
	}
}

func TestRender_ExperienceIsReverseChronological(t *testing.T) {
	out := fullResume().Render()
	acme, globex := strings.Index(out, "Acme"), strings.Index(out, "Globex")
	if acme < 0 || globex < 0 {
		t.Fatalf("companies missing from render:\n%s", out)
	}
	if acme > globex {
		t.Errorf("current role should render first:\n%s", out)
	}
}

func TestRender_CurrentRoleShowsPresent(t *testing.T) {
	out := fullResume().Render()
	if !strings.Contains(out, "Mar 2022 – Present") {
		t.Errorf("ongoing role should render as Present:\n%s", out)
	}
}

func TestRender_NoDatesDoesNotInventPresent(t *testing.T) {
	r := &Resume{Experience: []Experience{{Company: "Acme", Role: "Dev", Bullets: []string{"x"}}}}
	r.Normalize()
	if out := r.Render(); strings.Contains(out, "Present") {
		t.Errorf("undated role must not render a fabricated date:\n%s", out)
	}
}

func TestRender_ContactOnePerLine(t *testing.T) {
	out := fullResume().Render()
	// ATS parsers mis-read combined contact lines; assert each is alone.
	for _, v := range []string{"ada@example.com", "+1 555 0100", "London, UK"} {
		found := false
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) == v {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("contact value %q not on its own line:\n%s", v, out)
		}
	}
}

func TestRender_SkillGroupsIncludeUngrouped(t *testing.T) {
	r := &Resume{
		Skills:      []string{"Go", "Rust"},
		SkillGroups: []SkillGroup{{Category: "Languages", Skills: []string{"Go"}}},
	}
	r.Normalize()
	out := r.Render()
	if !strings.Contains(out, "Languages: Go") {
		t.Errorf("grouped skills not rendered:\n%s", out)
	}
	if !strings.Contains(out, "Rust") {
		t.Errorf("ungrouped skill dropped from render:\n%s", out)
	}
}

func TestRender_StableAcrossCalls(t *testing.T) {
	r := fullResume()
	if r.Render() != r.Render() {
		t.Error("Render is not deterministic")
	}
}
