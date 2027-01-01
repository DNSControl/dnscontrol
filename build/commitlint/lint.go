package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

// The rules below reproduce the commitlint configuration DNSControl used
// before this tool replaced it (@commitlint/config-conventional v21 plus the
// project's overrides). PR titles become the squash-merge commit subject, and
// .goreleaser.yml's changelog.groups match against them, so keep the two in
// step.

// allowedTypes is the list of Conventional Commits types a title may use.
var allowedTypes = []string{
	"build",
	"chore",
	"ci",
	"docs",
	"feat",
	"fix",
	"perf",
	"refactor",
	"style",
	"test",
	"BREAKING CHANGE",
	"BREAKING CHANGES",
}

const maxHeaderLength = 100

var (
	// headerPattern parses "type(scope)!: subject". The type may contain a
	// space so that "BREAKING CHANGE" and "BREAKING CHANGES" parse.
	headerPattern = regexp.MustCompile(`^([a-zA-Z ]+)(?:\(([^)]+)\))?(!)?: (.+)$`)

	providerScope = regexp.MustCompile(`^p/[A-Za-z0-9_.-]+$`)
	simpleScope   = regexp.MustCompile(`^(?i)[a-z0-9_.-]+$`)

	// quoted matches text in backticks, double quotes or single quotes,
	// which the subject-case rule ignores (it may hold proper names). An
	// apostrophe inside a word does not open or close a quote; Go's regexp
	// has no lookbehind, so that case is handled in stripQuoted.
	backtickOrDouble = regexp.MustCompile("`.*?`|\".*?\"")

	// chorePrefix and the skip-CI markers are removed before testing
	// whether a title is a bare release version ("chore: 4.2.0").
	chorePrefix    = regexp.MustCompile(`^chore(\([^)]+\))?:`)
	skipCIBrackets = regexp.MustCompile(`(?i)\[(skip|ci)(-|\s)(ci|skip)\]`)
	skipCIParens   = regexp.MustCompile(`(?i)\((skip|ci)(-|\s)(ci|skip)\)`)
	semverPattern  = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
)

// ignoredPatterns are titles commitlint skips by default: merges, reverts,
// fixups and release-version commits.
var ignoredPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^((Merge pull request)|(Merge (.*?) into (.*?)|(Merge branch (.*?)))$)`),
	regexp.MustCompile(`^(Merge tag (.*?))$`),
	regexp.MustCompile(`^(R|r)evert (.*)`),
	regexp.MustCompile(`^(R|r)eapply (.*)`),
	regexp.MustCompile(`^(amend|fixup|squash)!`),
	regexp.MustCompile(`^(Merged (.*?)(in|into) (.*)|Merged PR (.*): (.*))`),
	regexp.MustCompile(`^Merge remote-tracking branch(\s*)(.*)`),
	regexp.MustCompile(`^Automatic merge(.*)`),
	regexp.MustCompile(`^Auto-merged (.*?) into (.*)`),
}

// isIgnored reports whether a title is exempt from linting.
func isIgnored(header string) bool {
	for _, re := range ignoredPatterns {
		if re.MatchString(header) {
			return true
		}
	}
	stripped := chorePrefix.ReplaceAllString(header, "")
	stripped = skipCIBrackets.ReplaceAllString(stripped, "")
	stripped = skipCIParens.ReplaceAllString(stripped, "")
	return semverPattern.MatchString(strings.TrimSpace(stripped))
}

// lint checks one PR title and returns the problems found; none means it
// passes.
func lint(header string) []string {
	if isIgnored(header) {
		return nil
	}

	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	if n := len(utf16.Encode([]rune(header))); n > maxHeaderLength {
		add("header must not be longer than %d characters, current length is %d", maxHeaderLength, n)
	}
	if header != strings.TrimSpace(header) {
		add("header must not start or end with whitespace")
	}
	if strings.HasSuffix(header, ".") && !strings.HasSuffix(header, "...") {
		add("subject may not end with full stop")
	}

	m := headerPattern.FindStringSubmatch(header)
	if m == nil {
		add(`title must look like "type(scope): subject", e.g. "fix(p/ROUTE53): correct TTL rounding"`)
		return problems
	}
	typ, scope, subject := m[1], m[2], m[4]

	if !slices.Contains(allowedTypes, typ) {
		add("type must be one of [%s]", strings.Join(allowedTypes, ", "))
	}
	if scope != "" && !providerScope.MatchString(scope) && !simpleScope.MatchString(scope) {
		add(`scope must be a provider scope like "p/CLOUDFLAREAPI", or a simple word (e.g. "deps")`)
	}
	if startsUpper(subject) {
		add("subject must start with a lowercase letter")
	}
	return problems
}

// startsUpper is commitlint's subject-case rule as configured (never
// sentence-case, start-case, pascal-case or upper-case). For a subject that
// begins with a cased letter, that reduces to: after removing quoted text,
// the first character must not be uppercase.
func startsUpper(subject string) bool {
	first, _ := firstRune(strings.TrimLeft(subject, " \t"))
	if !unicode.IsLower(first) && !unicode.IsUpper(first) && !unicode.IsTitle(first) {
		return false
	}
	r, ok := firstRune(strings.TrimSpace(stripQuoted(subject)))
	if !ok {
		return false
	}
	// Matches JavaScript's upperFirst: a titlecase letter such as "ǅ" is
	// changed by toUpperCase, so commitlint does not count it as uppercase.
	return unicode.IsUpper(r)
}

// stripQuoted removes `...`, "..." and '...' spans. A single quote counts only
// when it is not next to a letter, mark or digit on the outside, so that
// apostrophes in words like "don't" are left alone.
func stripQuoted(s string) string {
	s = backtickOrDouble.ReplaceAllString(s, "")
	rs := []rune(s)
	isWord := func(i int) bool {
		if i < 0 || i >= len(rs) {
			return false
		}
		r := rs[i]
		return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r)
	}
	var out []rune
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\'' && !isWord(i-1) {
			// Find the nearest closing quote not followed by a word character.
			for j := i + 1; j < len(rs); j++ {
				if rs[j] == '\'' && !isWord(j+1) {
					i = j
					goto next
				}
			}
		}
		out = append(out, rs[i])
	next:
	}
	return string(out)
}

func firstRune(s string) (rune, bool) {
	for _, r := range s {
		return r, true
	}
	return 0, false
}
