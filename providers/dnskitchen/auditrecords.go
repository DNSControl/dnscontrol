package dnskitchen

import (
	"errors"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*dnskitchenProvider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}
	a.Add("TXT", rejectif.TxtHasDoubleQuotes)
	return append(a.Audit(records), auditALIAS(records)...)
}

func auditALIAS(records models.Records) []error {
	count := map[string]int{}
	for _, rc := range records {
		count[rc.GetLabel()]++
	}
	var errs []error
	for _, rc := range records {
		if rc.Type == "ALIAS" && rc.GetLabel() != "@" && count[rc.GetLabel()] > 1 {
			errs = append(errs, &rejectif.AuditError{Rec: rc, Err: errors.New("ALIAS below the apex is sent as a CNAME, which can't share its name with other records")})
		}
	}
	return errs
}
