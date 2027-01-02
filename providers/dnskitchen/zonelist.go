package dnskitchen

// ListZones returns the names of the zones on this account.
func (p *dnskitchenProvider) ListZones() ([]string, error) {
	return p.client.listZones()
}
