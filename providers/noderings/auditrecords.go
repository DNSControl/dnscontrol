package noderings

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// The API accepts TTLs from 30 seconds to one day.
const (
	minTTL = 30
	maxTTL = 86400
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*noderingsProvider) AuditRecords(records models.Records) []error {
	var errs []error
	for _, rc := range records {
		if rc.TTL < minTTL || rc.TTL > maxTTL {
			errs = append(errs, fmt.Errorf("%s %s: NodeRings needs a TTL from %d to %d seconds, got %d", rc.GetLabelFQDN(), rc.Type, minTTL, maxTTL, rc.TTL))
		}
	}
	return errs
}
