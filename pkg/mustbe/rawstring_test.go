package mustbe

import "testing"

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
