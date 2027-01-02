package netcupv2

// ListZones lists the CloudDNS-managed zones on this account.
func (p *netcupv2Provider) ListZones() ([]string, error) {
	return p.zoneCache.GetZoneNames()
}
