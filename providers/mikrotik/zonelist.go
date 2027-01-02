package mikrotik

import (
	"fmt"
	"sort"
)

// ListZones enumerates zones by fetching all static DNS records and grouping
// their names by effective second-level domain (e.g. "host.example.com" → "example.com").
// RouterOS has no native zone concept, so this is an approximation.
//
// If "zonehints" is configured in creds.json (comma-separated list of zone names),
// records are first matched against those hints (longest match wins). This enables
// correct zone detection for multi-label private zones like "internal.corp.local".
func (p *mikrotikProvider) ListZones() ([]string, error) {
	nativeRecords, err := p.getAllRecords()
	if err != nil {
		return nil, fmt.Errorf("mikrotik: failed to list records: %w", err)
	}

	seen := map[string]bool{}

	// Always include all configured zone hints so that new (empty) zones
	// pass the zone-existence check in the framework.
	for _, hint := range p.zoneHints {
		seen[hint] = true
	}

	for _, nr := range nativeRecords {
		if nr.Dynamic == "true" || nr.Disabled == "true" {
			continue
		}
		zone := p.detectZone(nr.Name)
		seen[zone] = true
	}

	zones := make([]string, 0, len(seen)+1)

	// Prepend the synthetic forwarder zone so that get-zones outputs it
	// before regular zones. This ensures forwarder entries (referenced by
	// name in MIKROTIK_FWD targets) are created before the zones that use them.
	fwds, err := p.getAllForwarders()
	if err == nil && len(fwds) > 0 {
		zones = append(zones, ForwarderZone)
	}

	for z := range seen {
		zones = append(zones, z)
	}
	sort.Strings(zones[len(zones)-len(seen):]) // sort only the regular zones

	return zones, nil
}
