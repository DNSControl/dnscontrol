package normalize

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
)

// checkR53WeightedGroupConsistency validates that all records sharing the same
// label+type+set_identifier have identical weight and health_check_id, since
// they map to a single Route 53 ResourceRecordSet.
func checkR53WeightedGroupConsistency(records models.Records) (errs []error) {
	type groupMeta struct {
		weight      string
		healthCheck string
	}
	groups := map[string]groupMeta{}
	weighted := map[models.RecordKey]bool{}

	for _, rc := range records {
		if r53meta.HasGeolocation(rc) && !r53meta.HasWeight(rc) {
			continue
		}
		sid := rc.Metadata[r53meta.SetIdentifier]
		if sid == "" {
			continue
		}
		effectiveType := r53meta.EffectiveType(rc)
		key := rc.GetLabelFQDN() + ":" + effectiveType + "!" + sid
		w := rc.Metadata[r53meta.Weight]
		if w != "" && !r53meta.HasGeolocation(rc) {
			weighted[models.RecordKey{NameFQDN: rc.GetLabelFQDN(), Type: effectiveType}] = true
		}
		hc := rc.Metadata[r53meta.HealthCheckID]

		if existing, ok := groups[key]; ok {
			if existing.weight != w {
				errs = append(errs, fmt.Errorf("R53 weighted group %q at %s %s has inconsistent weights (%s vs %s)", sid, rc.Type, rc.GetLabelFQDN(), existing.weight, w))
			}
			if existing.healthCheck != hc {
				errs = append(errs, fmt.Errorf("R53 weighted group %q at %s %s has inconsistent health check IDs (%s vs %s)", sid, rc.Type, rc.GetLabelFQDN(), existing.healthCheck, hc))
			}
		} else {
			groups[key] = groupMeta{weight: w, healthCheck: hc}
		}
	}
	// Set identifiers distinguish routed CNAMEs, but simple records cannot
	// coexist with weighted sets at the same name and effective DNS type.
	if len(weighted) > 0 {
		for _, rc := range records {
			if r53meta.HasWeight(rc) || r53meta.HasGeolocationKey(rc) {
				continue
			}
			key := models.RecordKey{NameFQDN: rc.GetLabelFQDN(), Type: r53meta.EffectiveType(rc)}
			if weighted[key] {
				errs = append(errs, recordErrorf(rc, "cannot mix R53 weighted and simple records at %s %s", key.Type, key.NameFQDN))
				delete(weighted, key)
			}
		}
	}
	return errs
}
