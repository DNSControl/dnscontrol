package route53

// ListZones lists the zones on this account.
func (r *route53Provider) ListZones() ([]string, error) {
	r.zonesMu.Lock()
	defer r.zonesMu.Unlock()
	var zones []string
	for i := range r.zonesByDomain {
		zones = append(zones, i)
	}
	return zones, nil
}
