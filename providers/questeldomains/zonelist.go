package questeldomains

// ListZones returns all the zones the token can reach.
func (p *questeldomainsProvider) ListZones() ([]string, error) {
	return p.api.listZones()
}
