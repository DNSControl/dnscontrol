package rejectif

import "testing"

// ultimate(s) returns the highest index of s, or -1 for the empty string.
// Its callers must guard against the empty string.
func TestUltimate(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want int
	}{
		{name: "empty string", s: "", want: -1},
		{name: "single char", s: "x", want: 0},
		{name: "multi char", s: "abc", want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ultimate(tt.s); got != tt.want {
				t.Errorf("ultimate(%q) = %d, want %d", tt.s, got, tt.want)
			}
		})
	}
}
