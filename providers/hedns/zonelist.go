package hedns

import "sort"

// ListZones list all zones on this provider.
func (c *hednsProvider) ListZones() ([]string, error) {
	domains, err := c.zoneCache.GetZoneNames()
	if err != nil {
		return nil, err
	}
	sort.Strings(domains)
	return domains, nil
}
