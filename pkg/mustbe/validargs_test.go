package mustbe

import "testing"

// The panicking shape is covered by TestProgrammerErrorIsNotConversionError.
func TestValidArgsAcceptsSpreadArgs(t *testing.T) {
	t.Parallel()
	tests := map[string][]any{
		"nil":                nil,
		"empty":              {},
		"one value":          {"a"},
		"one []string":       {[]string{"a", "b"}},
		"several values":     {"a", 1, true},
		"several []any":      {[]any{"a"}, []any{"b"}},
		"empty nested []any": {[]any{}, "x"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			if r := recovered(func() { ValidArgs(args) }); r != nil {
				t.Errorf("ValidArgs(%#v) panicked: %v", args, r)
			}
		})
	}
}
