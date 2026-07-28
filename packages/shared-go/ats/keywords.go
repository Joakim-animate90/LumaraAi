// Package ats scores résumés for applicant-tracking-system compatibility.
//
// Everything here is deterministic and free of AI calls. That is deliberate:
// a score the user sees must be reproducible, explainable, and unit-testable.
// The AI layer contributes qualitative judgement (rewrites, recommendations)
// on top of these numbers — it never produces the score itself.
package ats

import (
	"regexp"
	"sort"
	"strings"
)

// stopWords are ignored during keyword extraction. Job descriptions are full
// of boilerplate ("we are looking for a passionate candidate"), and counting
// those as keywords would drown out the technical signal.
var stopWords = map[string]bool{
	"a": true, "about": true, "above": true, "across": true, "after": true, "all": true,
	"also": true, "an": true, "and": true, "any": true, "are": true, "as": true, "at": true,
	"be": true, "been": true, "being": true, "best": true, "both": true, "but": true, "by": true,
	"can": true, "candidate": true, "could": true, "day": true, "do": true, "does": true,
	"each": true, "etc": true, "experience": true, "for": true, "from": true, "get": true,
	"good": true, "great": true, "had": true, "has": true, "have": true, "he": true, "her": true,
	"here": true, "him": true, "his": true, "how": true, "if": true, "in": true, "into": true,
	"is": true, "it": true, "its": true, "job": true, "join": true, "just": true, "like": true,
	"look": true, "looking": true, "made": true, "make": true, "many": true, "may": true,
	"me": true, "more": true, "most": true, "much": true, "must": true, "my": true, "need": true,
	"new": true, "no": true, "not": true, "now": true, "of": true, "on": true, "one": true,
	"only": true, "or": true, "other": true, "our": true, "out": true, "over": true, "own": true,
	"per": true, "plus": true, "role": true, "same": true, "see": true, "seeking": true,
	"she": true, "should": true, "so": true, "some": true, "strong": true, "such": true,
	"team": true, "than": true, "that": true, "the": true, "their": true, "them": true,
	"then": true, "there": true, "these": true, "they": true, "this": true, "those": true,
	"through": true, "to": true, "too": true, "up": true, "us": true, "use": true, "using": true,
	"very": true, "was": true, "we": true, "well": true, "were": true, "what": true, "when": true,
	"where": true, "which": true, "while": true, "who": true, "why": true, "will": true,
	"with": true, "within": true, "work": true, "working": true, "would": true, "you": true,
	"your": true, "years": true, "year": true, "ability": true, "including": true, "want": true,
	"who's": true, "you'll": true, "we're": true, "help": true, "build": true,
	"who’s": true, "you’ll": true, "we’re": true,

	// Job-description scaffolding. These words structure a posting rather than
	// name a skill; reporting "required" as a missing keyword is noise that
	// crowds out the genuine gaps a candidate should act on.
	"required": true, "require": true, "requires": true, "requirements": true,
	"preferred": true, "prefer": true, "nice": true, "bonus": true, "ideal": true,
	"responsibilities": true, "responsibility": true, "qualifications": true,
	"desired": true, "essential": true, "mandatory": true, "familiarity": true,
	"knowledge": true, "understanding": true, "proficiency": true, "proficient": true,
	"expertise": true, "background": true, "skills": true, "skill": true,
	"position": true, "opportunity": true, "company": true, "office": true,
	"salary": true, "benefits": true, "apply": true, "application": true,
	"minimum": true, "least": true, "able": true,
	"strongly": true, "excellent": true, "solid": true, "demonstrated": true,
	"proven": true, "track": true, "record": true, "hands": true, "deep": true,
}

// tokenRe keeps the characters that carry meaning in technology names:
// letters, digits, and the internal +/#/. of "C++", "C#", "Node.js", "CI/CD".
var tokenRe = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9+#./_-]*`)

// canonicalForms folds spelling variants onto one token so a résumé saying
// "NodeJS" matches a description saying "Node.js". Keys and values are
// lowercase. Without this, trivial spelling differences read as skill gaps.
var canonicalForms = map[string]string{
	"nodejs": "node.js", "node": "node.js", "node-js": "node.js",
	"golang":   "go",
	"postgres": "postgresql", "psql": "postgresql",
	"k8s": "kubernetes", "kube": "kubernetes",
	"js": "javascript", "ecmascript": "javascript",
	"ts":  "typescript",
	"py":  "python",
	"aws": "aws", "amazon-web-services": "aws",
	"gcp": "gcp", "google-cloud": "gcp",
	"ci/cd": "ci/cd", "cicd": "ci/cd", "ci-cd": "ci/cd",
	"rest": "rest", "restful": "rest", "rest-api": "rest", "restapi": "rest",
	"grpc": "grpc",
	"tdd":  "tdd", "test-driven": "tdd",
	"ml": "machine-learning", "machinelearning": "machine-learning",
	"k8":     "kubernetes",
	"dotnet": ".net", "net": ".net",
	"reactjs": "react", "react.js": "react",
	"vuejs": "vue", "vue.js": "vue",
	"mongo": "mongodb",
	"ms":    "", // stray initialism, drop
}

// Tokenize splits text into normalized, meaningful tokens. Stop words, pure
// punctuation, and single characters are dropped; variants are canonicalized.
func Tokenize(text string) []string {
	raw := tokenRe.FindAllString(strings.ToLower(text), -1)
	out := make([]string, 0, len(raw))
	for _, tok := range raw {
		if t := normalizeToken(tok); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func normalizeToken(tok string) string {
	// Trim trailing punctuation that regex kept as part of the token
	// ("go," never reaches here, but "node.js." can).
	tok = strings.Trim(tok, ".-_/")
	if tok == "" {
		return ""
	}
	if c, ok := canonicalForms[tok]; ok {
		return c
	}
	if len(tok) < 2 || stopWords[tok] {
		return ""
	}
	// Bare numbers ("5", "2024") are noise as keywords.
	if isAllDigits(tok) {
		return ""
	}
	return tok
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// TokenSet returns the unique tokens in text.
func TokenSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, t := range Tokenize(text) {
		set[t] = true
	}
	return set
}

// Phrases returns the unigrams plus the 2- and 3-word phrases in text.
// Multi-word skills ("machine learning", "test driven development") only
// match when we index phrases, and those are exactly the terms recruiters
// screen on.
func Phrases(text string) map[string]bool {
	toks := Tokenize(text)
	out := make(map[string]bool, len(toks)*3)
	for i, t := range toks {
		out[t] = true
		if i+1 < len(toks) {
			out[t+" "+toks[i+1]] = true
		}
		if i+2 < len(toks) {
			out[t+" "+toks[i+1]+" "+toks[i+2]] = true
		}
	}
	return out
}

// KeywordCount tallies token frequency, which drives keyword ranking.
func KeywordCount(text string) map[string]int {
	counts := map[string]int{}
	for _, t := range Tokenize(text) {
		counts[t]++
	}
	return counts
}

// TopKeywords returns the n most frequent tokens, ties broken alphabetically
// so results are stable across runs.
func TopKeywords(text string, n int) []string {
	counts := KeywordCount(text)
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if n > 0 && len(keys) > n {
		keys = keys[:n]
	}
	return keys
}
