package route53

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/DNSControl/dnscontrol/v5/models"
	"github.com/DNSControl/dnscontrol/v5/pkg/r53meta"
	"github.com/DNSControl/dnscontrol/v5/pkg/rejectif"
)

// AuditRecords returns a list of errors corresponding to the records
// that aren't supported by this provider.  If all records are
// supported, an empty list is returned.
func (*route53Provider) AuditRecords(records models.Records) []error {
	a := rejectif.Auditor{}

	a.Add("R53_ALIAS", rejectifTargetEqualsLabel) // Last verified 2023-03-01
	a.Add("*", rejectifInvalidR53Weight)

	return a.Audit(records)
}

// Normally this kind of function would be put in `pkg/rejectif` but
// since this is ROUTE53-specific, we'll include it here.

// rejectifTargetEqualsLabel rejects an ALIAS that would create a loop.
func rejectifTargetEqualsLabel(rc *models.RecordConfig) error {
	// TODO(tlim): auditrecords.go shouldn't be used to validate data. This kind of validation should be moved to pkg/normalize/.
	if (rc.GetLabelFQDN() + ".") == rc.AsR53ALIAS().Target {
		return errors.New("alias target loop")
	}
	return nil
}

// rejectifInvalidR53Weight validates Route 53 weighted routing metadata.
func rejectifInvalidR53Weight(rc *models.RecordConfig) error {
	// TODO(tlim): auditrecords.go shouldn't be used to validate data. This kind of validation should be moved to pkg/normalize/.
	if val, present := rc.Metadata[r53meta.Weight]; present && val == "" {
		return fmt.Errorf("r53_weight must not be empty on %s %s", rc.Type, rc.GetLabelFQDN())
	}
	// Geolocation records (including empty r53_geo_* keys and weight+geolocation
	// conflicts) are validated by pkg/normalize/checkzone_r53_geolocation.go.
	if r53meta.HasGeolocationKey(rc) {
		return nil
	}
	if val, present := rc.Metadata[r53meta.SetIdentifier]; present && val == "" {
		return fmt.Errorf("r53_set_identifier must not be empty on %s %s", rc.Type, rc.GetLabelFQDN())
	}

	weight := rc.Metadata[r53meta.Weight]
	setID := rc.Metadata[r53meta.SetIdentifier]

	if weight == "" && setID == "" {
		return nil
	}

	if weight != "" && setID == "" {
		return fmt.Errorf("r53_weight is set but r53_set_identifier is missing on %s %s", rc.Type, rc.GetLabelFQDN())
	}
	if weight == "" && setID != "" {
		return fmt.Errorf("r53_set_identifier requires r53_weight or Route53 geolocation on %s %s", rc.Type, rc.GetLabelFQDN())
	}

	w, err := strconv.ParseInt(weight, 10, 64)
	if err != nil {
		return fmt.Errorf("r53_weight %q is not a valid integer on %s %s", weight, rc.Type, rc.GetLabelFQDN())
	}
	if w < 0 || w > 255 {
		return fmt.Errorf("r53_weight %d must be between 0 and 255 on %s %s", w, rc.Type, rc.GetLabelFQDN())
	}

	if len(setID) > 128 {
		return fmt.Errorf("r53_set_identifier must be 128 characters or fewer on %s %s", rc.Type, rc.GetLabelFQDN())
	}

	return nil
}
