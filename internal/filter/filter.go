// Package filter decides whether a channel post is a junior/trainee Go vacancy.
package filter

import "regexp"

const (
	left  = `(?:^|[^\p{L}\p{N}_])`
	right = `(?:[^\p{L}\p{N}_]|$)`
)

// wrapped builds a case-insensitive regexp that matches p as a whole word.
// RE2's \b is ASCII-only, so explicit Unicode boundaries are used for Cyrillic.
func wrapped(p string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + left + `(?:` + p + `)` + right)
}

var (
	goPatterns = []*regexp.Regexp{
		wrapped(`golang`),
		wrapped(`go[\s-]*(?:developer|dev|engineer|programmer|backend|back-end|разработчик\p{L}*|программист\p{L}*|инженер\p{L}*|бэкенд\p{L}*)`),
		wrapped(`(?:developer|engineer|разработчик\p{L}*|программист\p{L}*|инженер\p{L}*)\s+(?:на\s+|in\s+|with\s+)?go`),
		// A bare "Go" is matched case-sensitively so that the verb "go" does not fire.
		regexp.MustCompile(left + `Go` + right),
	}

	// devopsPatterns: add more roles here (e.g. `platform engineer`, `cloud engineer`).
	devopsPatterns = []*regexp.Regexp{
		wrapped(`dev[\s-]?ops`),
		wrapped(`девопс\p{L}*`),
		wrapped(`sre`),
		wrapped(`site[\s-]?reliability`),
	}

	levelPattern = wrapped(
		`junior|trainee|intern(?:ship)?|entry[\s-]?level|` +
			`джун(?:а|у|ом|ы|ов|иор\p{L}*)?|` +
			`стаж[её]р\p{L}*|стажировк\p{L}*|трейни|интерн(?:а|у|ом|ы|ов)?`)
)

// Match reports whether text mentions a wanted role (Go or DevOps) AND a
// junior/trainee level. It deliberately favours recall: a human makes the final call.
func Match(text string) bool {
	if !levelPattern.MatchString(text) {
		return false
	}
	return matchAny(goPatterns, text) || matchAny(devopsPatterns, text)
}

func matchAny(patterns []*regexp.Regexp, text string) bool {
	for _, re := range patterns {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}
