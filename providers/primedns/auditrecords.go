package primedns

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// maxTTL is the highest TTL the PrimeDNS API accepts. The lowest one depends on the plan of the account, so the API
// checks it and the provider does not.
const maxTTL = 86400

// AuditRecords returns a list of errors corresponding to the records that PrimeDNS cannot store.
// If all records are supported, an empty list is returned.
func (*primednsProvider) AuditRecords(records models.Records) []error {
	var errs []error
	for _, rc := range records {
		if rc.TTL > maxTTL {
			errs = append(errs, fmt.Errorf("%s %s: PrimeDNS TTL must not be higher than %d seconds, got %d", rc.GetLabelFQDN(), rc.Type, maxTTL, rc.TTL))
		}
	}
	return errs
}
