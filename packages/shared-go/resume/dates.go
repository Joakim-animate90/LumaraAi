package resume

import (
	"regexp"
	"strconv"
	"strings"
)

// Date is a coarse resume date. Resumes rarely carry day precision and often
// carry only a year, so we deliberately model month/year only and treat a
// missing month as "unknown" rather than guessing January.
type Date struct {
	Year  int
	Month int // 1–12, or 0 when the source gave only a year
}

// rank converts a Date into a monotonically increasing integer for sorting.
// Missing months sort mid-year so a bare "2021" lands between "Jan 2021" and
// "Dec 2021" instead of being forced to either edge.
func (d Date) rank() int {
	m := d.Month
	if m == 0 {
		m = 6
	}
	return d.Year*12 + m
}

var monthNames = map[string]int{
	"jan": 1, "january": 1,
	"feb": 2, "february": 2,
	"mar": 3, "march": 3,
	"apr": 4, "april": 4,
	"may": 5,
	"jun": 6, "june": 6,
	"jul": 7, "july": 7,
	"aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10,
	"nov": 11, "november": 11,
	"dec": 12, "december": 12,
}

// currentTokens mark an ongoing role. Matched case-insensitively against the
// whole trimmed end-date value.
var currentTokens = map[string]bool{
	"present": true, "current": true, "now": true, "ongoing": true,
	"to date": true, "till date": true, "until now": true, "date": true,
	"today": true, "presently": true,
}

// IsCurrent reports whether an end-date value denotes an ongoing role. An
// empty end date counts as current: resumes routinely omit it for the present
// position.
func IsCurrent(end string) bool {
	e := strings.ToLower(strings.TrimSpace(end))
	if e == "" {
		return true
	}
	e = strings.Trim(e, ".–—-")
	e = collapseSpace(e)
	return currentTokens[e]
}

var (
	// "March 2021", "Mar. 2021", "Sep 2019"
	monthYearRe = regexp.MustCompile(`(?i)\b([a-z]{3,9})\.?\s+(\d{4})\b`)
	// "03/2021", "3-2021", "03.2021"
	numMonthYearRe = regexp.MustCompile(`\b(\d{1,2})[/\-.](\d{4})\b`)
	// "2021/03", "2021-03"
	yearNumMonthRe = regexp.MustCompile(`\b(\d{4})[/\-.](\d{1,2})\b`)
	// bare "2021"
	yearRe = regexp.MustCompile(`\b(19|20)\d{2}\b`)
)

// ParseDate extracts a coarse date from the free-form strings resumes use.
// It handles "Jan 2020", "01/2020", "2020-01", "2020", and tolerates
// surrounding noise. Returns ok=false when no year is present — callers must
// not treat a failed parse as a zero date.
func ParseDate(s string) (Date, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Date{}, false
	}

	if m := monthYearRe.FindStringSubmatch(s); m != nil {
		if mon, ok := monthNames[strings.ToLower(m[1])]; ok {
			if y, err := strconv.Atoi(m[2]); err == nil {
				return Date{Year: y, Month: mon}, true
			}
		}
	}
	if m := yearNumMonthRe.FindStringSubmatch(s); m != nil {
		y, err1 := strconv.Atoi(m[1])
		mon, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && mon >= 1 && mon <= 12 {
			return Date{Year: y, Month: mon}, true
		}
	}
	if m := numMonthYearRe.FindStringSubmatch(s); m != nil {
		mon, err1 := strconv.Atoi(m[1])
		y, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && mon >= 1 && mon <= 12 {
			return Date{Year: y, Month: mon}, true
		}
	}
	if m := yearRe.FindString(s); m != "" {
		if y, err := strconv.Atoi(m); err == nil {
			return Date{Year: y}, true
		}
	}
	return Date{}, false
}
