package ionos

// ListZones returns the names of the zones of the account.
func (p *ionosProvider) ListZones() ([]string, error) {
	return p.zoneCache.GetZoneNames()
}
