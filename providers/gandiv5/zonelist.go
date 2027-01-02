package gandiv5

// // ListZones lists the zones on this account.
func (client *gandiv5Provider) ListZones() ([]string, error) {
	g := newLiveDNSClient(client)

	listResp, err := withRetry("list zones", g.ListDomains)
	if err != nil {
		return nil, err
	}

	zones := make([]string, len(listResp))
	for i, zone := range listResp {
		zones[i] = zone.FQDN
	}
	return zones, nil
}
