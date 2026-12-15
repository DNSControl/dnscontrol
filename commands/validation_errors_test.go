package commands

import (
	"errors"
	"fmt"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/normalize"
)

func TestPrintValidationErrorsFatal(t *testing.T) {
	warning := &normalize.ValidationError{Severity: normalize.SeverityWarning, Err: errors.New("careful")}

	tests := []struct {
		name string
		errs []error
		want bool
	}{
		{"none", nil, false},
		{"only warnings", []error{warning, warning}, false},
		{"wrapped warning stays a warning", []error{fmt.Errorf("zone example.com: %w", warning)}, false},
		{"plain error", []error{errors.New("broken")}, true},
		{"warning and error", []error{warning, errors.New("broken")}, true},
		{"validation error", []error{&normalize.ValidationError{Err: errors.New("broken")}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PrintValidationErrors(tt.errs); got != tt.want {
				t.Errorf("PrintValidationErrors() = %v, want %v", got, tt.want)
			}
		})
	}
}
