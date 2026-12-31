package questeldomains

import (
	"errors"
	"regexp"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*questeldomainsProvider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}

	a.Add("TXT", rejectif.TxtIsEmpty) // Last verified 2026-12-04

	// The API does not decode RFC 1035 escapes on input (it stores `\\` as two
	// backslashes and `\"` as backslash+quote) but does encode them on output,
	// so such values are published wrong and never converge. An interior `"`
	// cannot be sent in any form (HTTP 422).
	a.Add("TXT", rejectif.TxtHasBackslash)    // Last verified 2026-12-31
	a.Add("TXT", rejectif.TxtHasDoubleQuotes) // Last verified 2026-12-31

	a.Add("SMIMEA", smimeaLabelNotHashed) // Last verified 2026-12-04

	return a.Audit(records)
}

var smimeaLabel = regexp.MustCompile(`(?i)^[0-9a-f]{56}\._smimecert(\.|$)`)

// smimeaLabelNotHashed rejects SMIMEA records whose name is not
// <sha2-224 of the local part>._smimecert (RFC 8162 section 3); the platform refuses other names.
func smimeaLabelNotHashed(rc *models.RecordConfig) error {
	if !smimeaLabel.MatchString(rc.GetLabel()) {
		return errors.New("SMIMEA names must be <56 hex digits>._smimecert[.name]")
	}
	return nil
}
