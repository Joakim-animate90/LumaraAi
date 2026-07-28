package engines

import (
	"strings"

	"github.com/lumara-ai/lumara/packages/shared-go/resume"
)

// The fabrication guard.
//
// Prompts tell the model not to invent facts. This code checks that it didn't.
// A prompt is a request; a guard is an assurance — and "the AI added a job you
// never had" is the single worst failure this product can have, because the
// user may not notice before a recruiter does.
//
// The guard compares an AI-produced résumé against its source and strips or
// reports entries whose hard facts do not appear in the original. Rewriting
// prose is allowed and expected; introducing a new employer, school,
// certification, or date is not.

// FabricationReport lists facts the model introduced that were absent from the
// source résumé.
type FabricationReport struct {
	AddedCompanies      []string `json:"added_companies,omitempty"`
	AddedSchools        []string `json:"added_schools,omitempty"`
	AddedCertifications []string `json:"added_certifications,omitempty"`
	AddedDates          []string `json:"added_dates,omitempty"`
}

// Clean reports whether nothing was fabricated.
func (f FabricationReport) Clean() bool {
	return len(f.AddedCompanies) == 0 && len(f.AddedSchools) == 0 &&
		len(f.AddedCertifications) == 0 && len(f.AddedDates) == 0
}

// DetectFabrication compares an optimized résumé against its source. It
// reports hard facts present in `got` but absent from `want`.
//
// Comparison is case- and whitespace-insensitive so a reformatted company name
// ("acme corp" vs "Acme Corp.") is not a false positive; the goal is catching
// wholesale invention, not punctuation drift.
func DetectFabrication(source, got *resume.Resume) FabricationReport {
	var rep FabricationReport

	srcCompanies := factSet(source.Experience, func(e resume.Experience) string { return e.Company })
	for _, e := range got.Experience {
		if e.Company == "" {
			continue
		}
		if !srcCompanies[factKey(e.Company)] {
			rep.AddedCompanies = append(rep.AddedCompanies, e.Company)
		}
	}

	srcSchools := factSet(source.Education, func(e resume.Education) string { return e.School })
	for _, e := range got.Education {
		if e.School == "" {
			continue
		}
		if !srcSchools[factKey(e.School)] {
			rep.AddedSchools = append(rep.AddedSchools, e.School)
		}
	}

	srcCerts := factSet(source.Certifications, func(c resume.Certification) string { return c.Name })
	for _, c := range got.Certifications {
		if c.Name == "" {
			continue
		}
		if !srcCerts[factKey(c.Name)] {
			rep.AddedCertifications = append(rep.AddedCertifications, c.Name)
		}
	}

	// Dates are checked per role: a model that shifts employment dates to close
	// a gap is fabricating tenure.
	srcDates := map[string]bool{}
	for _, e := range source.Experience {
		srcDates[factKey(e.Company+"|"+e.Start+"|"+e.End)] = true
	}
	for _, e := range got.Experience {
		if e.Start == "" && e.End == "" {
			continue
		}
		if !srcDates[factKey(e.Company+"|"+e.Start+"|"+e.End)] {
			// Only report when the company itself was legitimate — an invented
			// company is already reported above and would double-count.
			if srcCompanies[factKey(e.Company)] {
				rep.AddedDates = append(rep.AddedDates,
					strings.TrimSpace(e.Company+": "+e.Start+" – "+e.End))
			}
		}
	}
	return rep
}

// StripFabrications removes fabricated entries from an AI-produced résumé,
// returning the cleaned résumé and what was removed. Callers use this to
// deliver a truthful result even when the model misbehaves, rather than
// failing the whole job.
//
// Dates are corrected rather than dropped: the role is real, so we restore the
// source's dates instead of discarding the user's job history.
func StripFabrications(source, got *resume.Resume) (*resume.Resume, FabricationReport) {
	rep := DetectFabrication(source, got)
	if rep.Clean() {
		return got, rep
	}

	srcCompanies := factSet(source.Experience, func(e resume.Experience) string { return e.Company })
	srcSchools := factSet(source.Education, func(e resume.Education) string { return e.School })
	srcCerts := factSet(source.Certifications, func(c resume.Certification) string { return c.Name })

	// Index source roles so we can restore altered dates.
	srcRoleDates := map[string][2]string{}
	for _, e := range source.Experience {
		srcRoleDates[factKey(e.Company)] = [2]string{e.Start, e.End}
	}

	cleaned := *got // shallow copy; slices are rebuilt below

	var exp []resume.Experience
	for _, e := range got.Experience {
		if e.Company != "" && !srcCompanies[factKey(e.Company)] {
			continue // invented employer
		}
		if d, ok := srcRoleDates[factKey(e.Company)]; ok {
			e.Start, e.End = d[0], d[1] // restore authoritative dates
		}
		exp = append(exp, e)
	}
	cleaned.Experience = exp

	var edu []resume.Education
	for _, e := range got.Education {
		if e.School != "" && !srcSchools[factKey(e.School)] {
			continue
		}
		edu = append(edu, e)
	}
	cleaned.Education = edu

	var certs []resume.Certification
	for _, c := range got.Certifications {
		if c.Name != "" && !srcCerts[factKey(c.Name)] {
			continue
		}
		certs = append(certs, c)
	}
	cleaned.Certifications = certs

	cleaned.Normalize()
	return &cleaned, rep
}

// factKey normalizes a fact for comparison: lowercase, collapsed whitespace,
// and no trailing punctuation.
func factKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Join(strings.Fields(s), " ")
	return strings.Trim(s, ".,;:")
}

// factSet builds a lookup of normalized facts from a slice.
func factSet[T any](items []T, get func(T) string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		if v := get(it); v != "" {
			out[factKey(v)] = true
		}
	}
	return out
}
