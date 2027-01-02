package nameocean

// ListZones returns the zones in the account.
func (p *nameoceanProvider) ListZones() ([]string, error) {
	return p.listZones()
}
