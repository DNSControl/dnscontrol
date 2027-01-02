package openprovider

import (
	"sort"
	"strings"
)

// ListZones returns all DNS zones visible to the Openprovider account.
func (p *openproviderProvider) ListZones() ([]string, error) {
	zones, err := p.client.listZones()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(zones))
	for _, zone := range zones {
		if zone.Name != "" {
			names = append(names, strings.TrimSuffix(zone.Name, "."))
		}
	}
	sort.Strings(names)
	return names, nil
}
