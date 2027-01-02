package netbird

// ListZones returns the list of zones (domains) in this account.
func (api *netbirdProvider) ListZones() ([]string, error) {
	zones, err := api.listZones()
	if err != nil {
		return nil, err
	}

	var result []string
	for _, zone := range zones {
		result = append(result, zone.Domain)
	}
	return result, nil
}
