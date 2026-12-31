package normalize

import (
	"errors"
	"fmt"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/models"
)

func TestIsWarning(t *testing.T) {
	warn := warningf("careful")
	fatal := recordErrorf(&models.RecordConfig{}, "broken")

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"warning", warn, true},
		{"wrapped warning", fmt.Errorf("zone example.com: %w", warn), true},
		{"joined warning", errors.Join(warn), true},
		{"record error", fatal, false},
		{"wrapped record error", fmt.Errorf("zone example.com: %w", fatal), false},
		{"plain error", errors.New("plain"), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsWarning(tt.err); got != tt.want {
				t.Errorf("IsWarning(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsInfo(t *testing.T) {
	info := infof("fyi")
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"info", info, true},
		{"record info", recordInfof(&models.RecordConfig{}, "fyi"), true},
		{"wrapped info", fmt.Errorf("zone example.com: %w", info), true},
		{"warning", warningf("careful"), false},
		{"record error", recordErrorf(&models.RecordConfig{}, "broken"), false},
		{"plain error", errors.New("plain"), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsInfo(tt.err); got != tt.want {
				t.Errorf("IsInfo(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
	// Informational messages are not warnings.
	if IsWarning(info) {
		t.Errorf("IsWarning(info) = true, want false")
	}
}

func TestValidationErrorError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"no record", warningf("label %s is odd", "a_b"), "label a_b is odd"},
		{"record with position", recordErrorf(&models.RecordConfig{FilePos: "dnsconfig.js:3:5"}, "bad %s", "thing"), "dnsconfig.js:3:5: bad thing"},
		{"record without position", recordErrorf(&models.RecordConfig{}, "bad thing"), "bad thing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidationErrorUnwrap(t *testing.T) {
	sentinel := errors.New("sentinel")
	rec := &models.RecordConfig{FilePos: "dnsconfig.js:1:1"}
	err := recordErrorf(rec, "context: %w", sentinel)

	if !errors.Is(err, sentinel) {
		t.Errorf("errors.Is does not see through ValidationError")
	}
	var ve *ValidationError
	if !errors.As(fmt.Errorf("outer: %w", err), &ve) || ve.Rec != rec {
		t.Errorf("errors.As did not find the ValidationError and its record")
	}
}

// A check that fails on a record reports where the record was defined.
func TestCheckTargetsReportsRecord(t *testing.T) {
	dc := models.MustNewDomainConfig("foo.com")
	rec := dc.MustNewRecordConfigParse("@", 300, "CNAME", "bar.foo.com.")
	rec.FilePos = "dnsconfig.js:7:3"

	errs := checkTargets(rec, "foo.com")
	if len(errs) != 1 {
		t.Fatalf("got %d errors, want 1: %v", len(errs), errs)
	}
	var ve *ValidationError
	if !errors.As(errs[0], &ve) || ve.Rec != rec || ve.Severity != SeverityError {
		t.Fatalf("got %#v, want a fatal ValidationError for the record", errs[0])
	}
	want := "dnsconfig.js:7:3: CNAME foo.com: cannot create CNAME record for bare domain. Use ALIAS"
	if got := errs[0].Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
