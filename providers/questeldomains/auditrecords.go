package questeldomains

import (
	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*questeldomainsProvider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}

	// Record names and targets are host names; the platform refuses empty TXT strings.
	a.Add("TXT", rejectif.TxtIsEmpty) // Last verified 2026-11-23 (API validation, not yet integration tested)

	return a.Audit(records)
}
