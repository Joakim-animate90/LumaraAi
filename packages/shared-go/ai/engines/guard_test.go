package engines

import (
	"testing"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

func sourceResume() *resume.Resume {
	r := &resume.Resume{
		Header:  resume.Header{Name: "Ada Lovelace", Email: "ada@example.com"},
		Summary: "Backend engineer.",
		Experience: []resume.Experience{
			{Company: "Stawi", Role: "Backend Engineer", Start: "Mar 2022", End: "Present",
				Bullets: []string{"Built REST APIs"}},
			{Company: "vLex", Role: "Data Engineer", Start: "Jan 2020", End: "Feb 2022",
				Bullets: []string{"Managed crawlers"}},
		},
		Education:      []resume.Education{{School: "Kibabii University", Degree: "BSc"}},
		Certifications: []resume.Certification{{Name: "AWS Certified Cloud Practitioner", Issuer: "AWS"}},
		Skills:         []string{"Go", "Python"},
	}
	r.Normalize()
	return r
}

func TestDetectFabrication_CleanRewriteIsAllowed(t *testing.T) {
	src := sourceResume()

	// A legitimate optimization: prose rewritten, every hard fact preserved.
	got := sourceResume()
	got.Summary = "Backend engineer with a track record in distributed systems."
	got.Experience[0].Bullets = []string{"Designed and maintained scalable REST APIs"}

	rep := DetectFabrication(src, got)
	if !rep.Clean() {
		t.Fatalf("legitimate rewrite flagged as fabrication: %+v", rep)
	}
}

func TestDetectFabrication_CatchesInventedEmployer(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	got.Experience = append(got.Experience, resume.Experience{
		Company: "Google", Role: "Staff Engineer", Start: "2019", End: "2020",
	})

	rep := DetectFabrication(src, got)
	if rep.Clean() {
		t.Fatal("invented employer not detected")
	}
	if len(rep.AddedCompanies) != 1 || rep.AddedCompanies[0] != "Google" {
		t.Errorf("AddedCompanies = %v, want [Google]", rep.AddedCompanies)
	}
}

func TestDetectFabrication_CatchesInventedCertification(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	got.Certifications = append(got.Certifications,
		resume.Certification{Name: "Certified Kubernetes Administrator", Issuer: "CNCF"})

	rep := DetectFabrication(src, got)
	if len(rep.AddedCertifications) != 1 {
		t.Fatalf("AddedCertifications = %v, want the invented CKA", rep.AddedCertifications)
	}
}

func TestDetectFabrication_CatchesInventedSchool(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	got.Education = append(got.Education, resume.Education{School: "MIT", Degree: "PhD"})

	if rep := DetectFabrication(src, got); len(rep.AddedSchools) != 1 {
		t.Fatalf("AddedSchools = %v, want [MIT]", rep.AddedSchools)
	}
}

func TestDetectFabrication_CatchesShiftedDates(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	// Closing an employment gap by back-dating a real role is still fabrication.
	for i := range got.Experience {
		if got.Experience[i].Company == "vLex" {
			got.Experience[i].Start = "Jan 2018"
		}
	}

	rep := DetectFabrication(src, got)
	if len(rep.AddedDates) == 0 {
		t.Fatal("shifted employment dates not detected")
	}
}

func TestDetectFabrication_IgnoresCosmeticFormatting(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	// Same facts, different punctuation/casing/whitespace.
	got.Experience[0].Company = "  stawi  "
	got.Education[0].School = "kibabii university."

	got.Normalize()
	if rep := DetectFabrication(src, got); !rep.Clean() {
		t.Errorf("cosmetic differences flagged as fabrication: %+v", rep)
	}
}

func TestStripFabrications_RemovesInventedEntries(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	got.Experience = append(got.Experience, resume.Experience{
		Company: "Google", Role: "Staff Engineer", Start: "2019", End: "2020"})
	got.Certifications = append(got.Certifications,
		resume.Certification{Name: "CKA", Issuer: "CNCF"})
	got.Education = append(got.Education, resume.Education{School: "MIT"})

	cleaned, rep := StripFabrications(src, got)
	if rep.Clean() {
		t.Fatal("expected fabrications to be reported")
	}
	for _, e := range cleaned.Experience {
		if e.Company == "Google" {
			t.Error("invented employer survived stripping")
		}
	}
	for _, c := range cleaned.Certifications {
		if c.Name == "CKA" {
			t.Error("invented certification survived stripping")
		}
	}
	for _, e := range cleaned.Education {
		if e.School == "MIT" {
			t.Error("invented school survived stripping")
		}
	}
	// Genuine history must be untouched.
	if len(cleaned.Experience) != 2 {
		t.Errorf("real roles lost: %d remain, want 2", len(cleaned.Experience))
	}
}

func TestStripFabrications_RestoresAlteredDatesRatherThanDroppingRole(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	for i := range got.Experience {
		if got.Experience[i].Company == "vLex" {
			got.Experience[i].Start = "Jan 2018" // fabricated tenure
		}
	}

	cleaned, rep := StripFabrications(src, got)
	if rep.Clean() {
		t.Fatal("date fabrication not reported")
	}
	// The role is real, so it stays — with the authoritative dates restored.
	var found bool
	for _, e := range cleaned.Experience {
		if e.Company == "vLex" {
			found = true
			if e.Start != "Jan 2020" {
				t.Errorf("start = %q, want the source's Jan 2020", e.Start)
			}
		}
	}
	if !found {
		t.Error("real role was dropped instead of having its dates corrected")
	}
}

func TestStripFabrications_CleanInputPassesThroughUnchanged(t *testing.T) {
	src := sourceResume()
	got := sourceResume()
	got.Summary = "Rewritten summary, same facts."

	cleaned, rep := StripFabrications(src, got)
	if !rep.Clean() {
		t.Errorf("clean rewrite reported fabrication: %+v", rep)
	}
	if cleaned.Summary != "Rewritten summary, same facts." {
		t.Error("legitimate prose rewrite was reverted")
	}
	if len(cleaned.Experience) != 2 {
		t.Errorf("roles changed: %d, want 2", len(cleaned.Experience))
	}
}
