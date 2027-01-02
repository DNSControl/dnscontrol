package normalize

import (
	"fmt"

	"github.com/DNSControl/dnscontrol/v5/models"
)

// normalizeZoneGroups validates a zone's group names (see SET_ZONE_GROUPS())
// and removes duplicates, keeping the first of each. It returns an error for
// each invalid name.
func normalizeZoneGroups(d *models.DomainConfig) (errs []error) {
	if len(d.ZoneGroups) == 0 {
		return nil
	}
	seen := map[string]bool{}
	groups := make([]string, 0, len(d.ZoneGroups))
	for _, g := range d.ZoneGroups {
		if err := models.ValidateZoneGroupName(g); err != nil {
			errs = append(errs, fmt.Errorf("zone %s: SET_ZONE_GROUPS: %w", d.UniqueName, err))
			continue
		}
		if !seen[g] {
			seen[g] = true
			groups = append(groups, g)
		}
	}
	d.ZoneGroups = groups
	return errs
}
