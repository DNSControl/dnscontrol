package netcupv2

import (
	"errors"
	"regexp"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*netcupv2Provider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}

	a.Add("TXT", rejectif.TxtHasDoubleQuotes) // Last verified 2026-12-20
	a.Add("TXT", rejectif.TxtHasBackslash)    // Last verified 2026-12-20
	a.Add("SMIMEA", smimeaLabelNotHashed)     // Last verified 2026-12-20

	return a.Audit(records)
}

var smimeaLabel = regexp.MustCompile(`(?i)^[0-9a-f]{56}\._smimecert(\.|$)`)

// smimeaLabelNotHashed rejects SMIMEA records whose name is not
// <sha2-224 of the local part>._smimecert (RFC 8162 section 3).
func smimeaLabelNotHashed(rc *models.RecordConfig) error {
	if !smimeaLabel.MatchString(rc.GetLabel()) {
		return errors.New("SMIMEA names must be <56 hex digits>._smimecert[.name]")
	}
	return nil
}
