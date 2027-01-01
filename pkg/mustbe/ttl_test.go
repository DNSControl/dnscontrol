package mustbe

import "testing"

func TestTTLDuration(t *testing.T) {
	t.Parallel()
	good := []struct {
		in   any
		want uint32
	}{
		{300.0, 300},
		{uint32(300), 300},
		{"300", 300},
		{"300s", 300},
		{"5m", 300},
		{"1h", 3600},
		{"1d", 86400},
		{"1w", 604800},
		{"1n", 2592000},
		{"1y", 31536000},
		{"0", 0},
		{"4294967295", 4294967295},
	}
	for _, tt := range good {
		if got := TTLDuration(tt.in); got != tt.want {
			t.Errorf("TTLDuration(%#v) = %d, want %d", tt.in, got, tt.want)
		}
	}
	for name, in := range map[string]any{
		"empty":          "",
		"unknown unit":   "5x",
		"two units":      "1h30m",
		"negative":       "-5",
		"space":          " 5",
		"overflow":       "4294967296",
		"unit overflow":  "200y",
		"negative float": -1.0,
		"bool":           true,
	} {
		t.Run(name, func(t *testing.T) {
			requireConversionPanic(t, func() { TTLDuration(in) })
		})
	}
}
