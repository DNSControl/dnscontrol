package cloudflare

// ListZones returns a list of the DNS zones.
func (c *cloudflareProvider) ListZones() ([]string, error) {
	return c.zoneCache.GetZoneNames()
}
