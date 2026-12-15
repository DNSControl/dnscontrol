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
		{1, true},
		{"1", true},
		{"false", false},
		{0, false},
		{"0", false},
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
		"empty string":     "",
		"int out of range": 2,
		"unsupported type": 1.0,
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { Bool(in) })
			requireConversionPanic(t, func() { BoolString(in) })
		})
	}
}
