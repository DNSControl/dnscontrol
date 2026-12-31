package mustbe

import (
	"slices"
	"testing"
)

// stringer is a non-string type that formats itself with %s.
type stringer struct{}

func (stringer) String() string { return "MiXeD" }

func TestRawString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		in                  any
		raw, upper, lowered string
	}{
		{"string", "Ex Ample", "Ex Ample", "EX AMPLE", "ex ample"},
		{"empty", "", "", "", ""},
		{"Stringer", stringer{}, "MiXeD", "MIXED", "mixed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RawString(tt.in); got != tt.raw {
				t.Errorf("RawString() = %q, want %q", got, tt.raw)
			}
			if got := ToUpperRawString(tt.in); got != tt.upper {
				t.Errorf("ToUpperRawString() = %q, want %q", got, tt.upper)
			}
			if got := ToLowerRawString(tt.in); got != tt.lowered {
				t.Errorf("ToLowerRawString() = %q, want %q", got, tt.lowered)
			}
		})
	}
}

func TestString(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "Ex Ample"} {
		if got := String(in); got != in {
			t.Errorf("String(%q) = %q", in, got)
		}
	}
	for name, in := range map[string]any{
		"number":   5.0,
		"bool":     true,
		"nil":      nil,
		"Stringer": stringer{},
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { String(in) })
		})
	}
}

func TestRawStrings(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		in   any
		want []string
	}{
		{"[]string", []string{"a", "b"}, []string{"a", "b"}},
		{"[]any", []any{"a", "b"}, []string{"a", "b"}},
		{"empty", []any{}, []string{}},
	}
	for _, tt := range good {
		t.Run(tt.name, func(t *testing.T) {
			if got := RawStrings(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("RawStrings(%#v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	for name, in := range map[string]any{
		"string":          "a",
		"nil":             nil,
		"item not string": []any{"a", 5.0},
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { RawStrings(in) })
		})
	}
}
