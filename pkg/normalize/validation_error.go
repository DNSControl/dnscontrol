package normalize

import (
	"errors"
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// Severity says whether a ValidationError should stop execution.
type Severity int

const (
	// SeverityError is a problem that must be fixed before continuing.
	SeverityError Severity = iota
	// SeverityWarning is likely a problem, but should not stop execution.
	SeverityWarning
)

// ValidationError is a problem found by ValidateAndNormalizeConfig that
// carries more than a message: how severe it is and, when the problem is
// about a single record, which record.
//
// An error that is not a ValidationError (and does not wrap one) is fatal.
type ValidationError struct {
	Severity Severity
	// Rec is the record at fault, or nil if the problem is not about a
	// single record. It supplies the position in dnsconfig.js.
	Rec *models.RecordConfig
	Err error
}

// Error returns the message, prefixed by the record's position in
// dnsconfig.js when that is known.
func (e *ValidationError) Error() string {
	if e.Rec != nil && e.Rec.FilePos != "" {
		return e.Rec.FilePos + ": " + e.Err.Error()
	}
	return e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *ValidationError) Unwrap() error { return e.Err }

// IsWarning reports whether err is, or wraps, a ValidationError that is
// only a warning. Any other error is fatal.
func IsWarning(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve) && ve.Severity == SeverityWarning
}

// warningf returns a warning that is not about a single record.
func warningf(format string, a ...any) error {
	return &ValidationError{Severity: SeverityWarning, Err: fmt.Errorf(format, a...)}
}

// recordErrorf returns a fatal error about rec.
func recordErrorf(rec *models.RecordConfig, format string, a ...any) error {
	return &ValidationError{Rec: rec, Err: fmt.Errorf(format, a...)}
}
