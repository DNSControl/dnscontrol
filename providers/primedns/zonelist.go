package primedns

import "strings"

// ListZones returns the zones of the account (used by "dnscontrol get-zones").
func (p *primednsProvider) ListZones() ([]string, error) {
	zones, err := p.listZones()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(zones))
	for _, z := range zones {
		names = append(names, strings.TrimSuffix(z.Name, "."))
	}
	return names, nil
}
