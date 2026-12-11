package rejectif

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// AuditError reports that a record failed a check, and why. Use errors.As
// to find the record, and errors.Is to test for the check's own error.
type AuditError struct {
	Rec *models.RecordConfig
	Err error
}

// Error returns the reason, prefixed by the record's type and name.
func (e *AuditError) Error() string {
	return fmt.Sprintf("%s %s: %s", e.Rec.Type, e.Rec.GetLabelFQDN(), e.Err)
}

// Unwrap returns the error returned by the check.
func (e *AuditError) Unwrap() error { return e.Err }

// Auditor stores a list of checks to be executed during Audit().
type Auditor struct {
	checksFor map[string][]checker
}

type checker = func(*models.RecordConfig) error

// Add registers a function to call on each record of a given type.
func (aud *Auditor) Add(rtype string, fn checker) {
	if aud.checksFor == nil {
		aud.checksFor = map[string][]checker{}
	}
	aud.checksFor[rtype] = append(aud.checksFor[rtype], fn)

	// SPF records get any checkers that TXT records do.
	if rtype == "TXT" {
		aud.Add("SPF", fn)
	}
}

// Audit performs the audit. For each record it calls each function in
// the list of checks. Each error returned is an *AuditError that identifies
// the record that failed the check.
func (aud *Auditor) Audit(records models.Records) (errs []error) {
	// No checks? Exit early.
	if aud.checksFor == nil {
		return nil
	}

	// For each record, call the checks for that type, gather errors.
	for _, rc := range records {
		// First, run type-specific checks
		for _, f := range aud.checksFor[rc.Type] {
			e := f(rc)
			if e != nil {
				errs = append(errs, &AuditError{Rec: rc, Err: e})
			}
		}
		// Then, run wildcard checks that apply to all record types
		for _, f := range aud.checksFor["*"] {
			e := f(rc)
			if e != nil {
				errs = append(errs, &AuditError{Rec: rc, Err: e})
			}
		}
	}

	return errs
}
