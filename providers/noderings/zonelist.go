package noderings

// ListZones returns the zones of the account (used by "dnscontrol get-zones").
func (p *noderingsProvider) ListZones() ([]string, error) {
	zones, err := p.loadZones(true)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(zones))
	for _, z := range zones {
		names = append(names, zoneKey(z.Name))
	}
	return names, nil
}
