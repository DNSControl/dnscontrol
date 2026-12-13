package mustbe

import "testing"

func TestBool(t *testing.T) {
	t.Parallel()
	good := []struct {
		in   any
		want bool
	}{
		{true, true},
		{false, false},
		{"true", true},
		{"TRUE", true},
		{"1", true},
		{"false", false},
		{"0", false},
		{"", false}, // an empty string means false
	}
	for _, tt := range good {
		if got := Bool(tt.in); got != tt.want {
			t.Errorf("Bool(%#v) = %v, want %v", tt.in, got, tt.want)
		}
		wantStr := "false"
		if tt.want {
			wantStr = "true"
		}
		if got := BoolString(tt.in); got != wantStr {
			t.Errorf("BoolString(%#v) = %q, want %q", tt.in, got, wantStr)
		}
	}
	for name, in := range map[string]any{
		"bad string":       "maybe",
		"unsupported type": 1,
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { Bool(in) })
			requireConversionPanic(t, func() { BoolString(in) })
		})
	}
}
