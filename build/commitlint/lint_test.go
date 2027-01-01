package main

import "testing"

func TestLint(t *testing.T) {
	long := "docs: "
	for range 94 {
		long += "a"
	}
	tests := []struct {
		title string
		ok    bool
	}{
		// Accepted.
		{"fix(p/ROUTE53): correct TTL rounding", true},
		{"feat(p/BIND)!: drop old syntax", true},
		{"feat!: drop old syntax", true},
		{"chore(deps): update dependencies", true},
		{"build(deps-dev): bump @commitlint/config-conventional from 21.2.4 to 21.3.0 (#5327)", true},
		{"BREAKING CHANGE: remove foo", true},
		{"BREAKING CHANGES: remove foo", true},
		{"BREAKING CHANGE(p/BIND): remove foo", true},
		{"fix: thing...", true},
		{"fix: `Foo` is broken", true},
		{`fix: "Foo" is broken`, true},
		{"fix: 'Foo' is broken", true},
		{"fix: iOS support", true},
		{"fix: 2FA support", true},
		{"fix: (Paren) first", true},
		{"fix: ǅ titlecase", true},
		{long, true}, // exactly 100 characters

		// Ignored, like commitlint's defaults.
		{`Revert "fix: something"`, true},
		{"Merge pull request #12 from x/y", true},
		{"fixup! fix: something", true},
		{"chore: 4.2.0", true},
		{"v4.2.0", true},

		// Rejected.
		{"fix(p/ROUTE53): Fix TTL rounding", false}, // subject case
		{"fix: Über thing", false},
		{"FEATURE: add thing", false}, // unknown type
		{"Feat: capital type", false},
		{"ROUTE53: old style", false},
		{"npm upgrade", false},                 // no type
		{"fix: thing.", false},                 // full stop
		{" fix: leading space", false},         // whitespace
		{"fix: trailing space ", false},        // whitespace
		{"feat(foo bar): spaced scope", false}, // scope
		{"feat(a,b): multi", false},            // scope
		{"fix:", false},                        // no subject
		{long + "a", false},                    // 101 characters
		{"revert: undo thing", false},          // not in the type list
	}
	for _, tt := range tests {
		got := lint(tt.title)
		if (len(got) == 0) != tt.ok {
			t.Errorf("lint(%q) = %q, want ok=%v", tt.title, got, tt.ok)
		}
	}
}

func TestStripQuoted(t *testing.T) {
	tests := map[string]string{
		"don't 'Break' it": "don't  it",
		"it's fine":        "it's fine",
		"`a` b":            " b",
		`"a" B`:            " B",
	}
	for in, want := range tests {
		if got := stripQuoted(in); got != want {
			t.Errorf("stripQuoted(%q) = %q, want %q", in, got, want)
		}
	}
}
