package commands

import "testing"

func TestValidationSummary(t *testing.T) {
	tests := []struct {
		nErr, nWarn, nInfo int
		want               string
	}{
		{1, 0, 0, "1 error"},
		{2, 0, 0, "2 errors"},
		{0, 1, 0, "1 warning"},
		{0, 3, 0, "3 warnings"},
		{0, 0, 1, "1 informational message"},
		{0, 0, 2, "2 informational messages"},
		{1, 2, 0, "1 error, 2 warnings"},
		{2, 1, 1, "2 errors, 1 warning, 1 informational message"},
		{0, 1, 2, "1 warning, 2 informational messages"},
	}
	for _, tt := range tests {
		if got := validationSummary(tt.nErr, tt.nWarn, tt.nInfo); got != tt.want {
			t.Errorf("validationSummary(%d, %d, %d) = %q, want %q", tt.nErr, tt.nWarn, tt.nInfo, got, tt.want)
		}
	}
}
