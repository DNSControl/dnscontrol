package normalize

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// checkZoneGroups returns an error for each invalid or repeated group name.
func checkZoneGroups(d *models.DomainConfig) (errs []error) {
	seen := map[string]bool{}
	for _, g := range d.ZoneGroups {
		if err := models.ValidateZoneGroupName(g); err != nil {
			errs = append(errs, fmt.Errorf("zone %s: %w", d.UniqueName, err))
			continue
		}
		if seen[g] {
			errs = append(errs, fmt.Errorf("zone %s: group %q is listed more than once", d.UniqueName, g))
		}
		seen[g] = true
	}
	return errs
}
